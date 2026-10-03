import time

import pytest
from fastapi.testclient import TestClient
from jose import jwt

import app.auth as auth
import app.routers.reports as reports
from app.config import get_settings
from app.database import get_db
from app.main import app

SECRET = "test-secret"
ENDPOINT = "/reports/department-summary"


def make_token(secret=SECRET, token_type="access", roles=("admin",), exp_delta=3600, issuer="dgt-saas", **extra):
    now = int(time.time())
    claims = {
        "user_id": "u1",
        "name": "Tester",
        "roles": list(roles),
        "token_type": token_type,
        "token_id": "tid",
        "iss": issuer,
        "sub": "u1",
        "iat": now,
        "nbf": now,
        "exp": now + exp_delta,
        **extra,
    }
    return jwt.encode(claims, secret, algorithm="HS256")


class FakeReportService:
    def __init__(self, db):
        pass

    def get_department_summary_report(self, page, page_size):
        return [], 0


@pytest.fixture
def client(monkeypatch):
    monkeypatch.setattr(reports, "ReportService", FakeReportService)
    monkeypatch.setattr(auth, "session_exists", lambda settings, token_id: True)
    app.dependency_overrides[get_db] = lambda: None
    get_settings.cache_clear()
    yield TestClient(app)
    app.dependency_overrides.clear()
    get_settings.cache_clear()


@pytest.fixture
def dev_mode(monkeypatch):
    monkeypatch.setenv("APP_ENV", "development")
    get_settings.cache_clear()


def bearer(token):
    return {"Authorization": f"Bearer {token}"}


def test_health_is_public(client):
    assert client.get("/health").status_code == 200


def test_missing_header_rejected(client):
    resp = client.get(ENDPOINT)
    assert resp.status_code == 401
    assert resp.headers["www-authenticate"] == "Bearer"


def test_non_bearer_scheme_rejected(client):
    assert client.get(ENDPOINT, headers={"Authorization": make_token()}).status_code == 401


def test_valid_admin_token(client):
    resp = client.get(ENDPOINT, headers=bearer(make_token()))
    assert resp.status_code == 200
    assert resp.json()["total"] == 0


def test_expired_token_rejected(client):
    resp = client.get(ENDPOINT, headers=bearer(make_token(exp_delta=-10)))
    assert resp.status_code == 401
    assert resp.json()["detail"] == "Token expired"


def test_wrong_signature_rejected(client):
    assert client.get(ENDPOINT, headers=bearer(make_token(secret="other"))).status_code == 401


def test_wrong_issuer_rejected(client):
    assert client.get(ENDPOINT, headers=bearer(make_token(issuer="evil"))).status_code == 401


def test_refresh_token_rejected(client):
    resp = client.get(ENDPOINT, headers=bearer(make_token(token_type="refresh", roles=())))
    assert resp.status_code == 401
    assert resp.json()["detail"] == "Invalid token type"


def test_mock_token_rejected_outside_dev(client):
    assert client.get(ENDPOINT, headers=bearer("mock-dev-token-123")).status_code == 401


def test_mock_token_accepted_in_dev(client, dev_mode):
    assert client.get(ENDPOINT, headers=bearer("mock-dev-token-123")).status_code == 200


def test_non_admin_with_permission(client, monkeypatch):
    calls = []

    def fake_lookup(db, user_id, codes):
        calls.append((user_id, codes))
        return True

    monkeypatch.setattr(auth, "user_has_any_permission", fake_lookup)
    resp = client.get(ENDPOINT, headers=bearer(make_token(roles=("hr",))))
    assert resp.status_code == 200
    assert calls == [("u1", ["menu:reports"])]


def test_non_admin_without_permission_forbidden(client, monkeypatch):
    monkeypatch.setattr(auth, "user_has_any_permission", lambda db, user_id, codes: False)
    assert client.get(ENDPOINT, headers=bearer(make_token(roles=("employee",)))).status_code == 403


def test_download_outside_export_dir_rejected(client):
    resp = client.get("/reports/download", params={"path": "/etc/passwd"}, headers=bearer(make_token()))
    assert resp.status_code == 404


def test_startup_requires_secret_outside_dev(monkeypatch):
    # Empty (not unset) so a developer's ../.env can't supply the secret.
    monkeypatch.setenv("JWT_SECRET", "")
    monkeypatch.setenv("JWT_SECRET_KEY", "")
    monkeypatch.setenv("APP_ENV", "production")
    get_settings.cache_clear()
    try:
        with pytest.raises(RuntimeError):
            auth.validate_auth_settings(get_settings())
        monkeypatch.setenv("APP_ENV", "development")
        get_settings.cache_clear()
        auth.validate_auth_settings(get_settings())
    finally:
        get_settings.cache_clear()


def test_secret_falls_back_to_jwt_secret_key(monkeypatch):
    monkeypatch.delenv("JWT_SECRET", raising=False)
    monkeypatch.setenv("JWT_SECRET_KEY", "from-backend-name")
    get_settings.cache_clear()
    try:
        assert get_settings().jwt_secret == "from-backend-name"
    finally:
        get_settings.cache_clear()


def test_logged_out_session_rejected(client, monkeypatch):
    monkeypatch.setattr(auth, "session_exists", lambda settings, token_id: False)
    resp = client.get(ENDPOINT, headers=bearer(make_token()))
    assert resp.status_code == 401


def test_session_store_error_fails_closed(client, monkeypatch):
    def boom(settings, token_id):
        raise auth.redis.ConnectionError("down")

    monkeypatch.setattr(auth, "session_exists", boom)
    resp = client.get(ENDPOINT, headers=bearer(make_token()))
    assert resp.status_code == 401


def test_token_without_token_id_rejected(client):
    now = int(time.time())
    token = jwt.encode(
        {"user_id": "u1", "roles": ["admin"], "token_type": "access", "iss": "dgt-saas",
         "iat": now, "nbf": now, "exp": now + 3600},
        SECRET, algorithm="HS256",
    )
    resp = client.get(ENDPOINT, headers=bearer(token))
    assert resp.status_code == 401
