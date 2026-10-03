"""Authentication / authorization for report endpoints.

Tokens are the HS256 access tokens issued by the Go backend
(backend/internal/modules/auth/jwt.go): claims user_id, roles, token_type
("access" | "refresh"), iss "dgt-saas", exp/nbf/iat.

Permissions mirror the Go RBACMiddleware.checkDBPermission: the "admin" role
passes every check, other users need the permission code granted through
user_roles -> role_permissions -> permissions (see
backend/migrations/000009_user_role_permission.up.sql).
"""
from dataclasses import dataclass, field
from functools import lru_cache
from typing import Callable, List

import redis
from fastapi import Depends, HTTPException, Request, status
from jose import ExpiredSignatureError, JWTError, jwt
from sqlalchemy import text
from sqlalchemy.orm import Session

from app.config import Settings, get_settings
from app.database import get_db

MOCK_DEV_TOKEN_PREFIX = "mock-dev-token"
SESSION_KEY_PREFIX = "auth:session:"


@dataclass
class CurrentUser:
    user_id: str
    roles: List[str] = field(default_factory=list)
    employee_id: int = 0
    name: str = ""

    @property
    def is_admin(self) -> bool:
        return "admin" in self.roles


def is_dev_mode(settings: Settings) -> bool:
    return settings.app_env == "development"


def validate_auth_settings(settings: Settings) -> None:
    """Fail fast at startup when no JWT secret is configured outside development."""
    if not settings.jwt_secret and not is_dev_mode(settings):
        raise RuntimeError(
            "JWT_SECRET (or JWT_SECRET_KEY) must be set when APP_ENV is not 'development'"
        )


def _unauthorized(detail: str) -> HTTPException:
    return HTTPException(
        status_code=status.HTTP_401_UNAUTHORIZED,
        detail=detail,
        headers={"WWW-Authenticate": "Bearer"},
    )


@lru_cache()
def _session_redis(url: str) -> redis.Redis:
    return redis.Redis.from_url(url, socket_timeout=2, socket_connect_timeout=2)


def session_exists(settings: Settings, token_id: str) -> bool:
    """Whether the backend still holds the login session; logout deletes it."""
    client = _session_redis(settings.session_redis_url or settings.redis_url)
    return bool(client.exists(SESSION_KEY_PREFIX + token_id))


def get_current_user(request: Request) -> CurrentUser:
    """Require a valid backend-issued access token in `Authorization: Bearer <jwt>`."""
    settings = get_settings()

    auth_header = request.headers.get("Authorization", "")
    scheme, _, token = auth_header.partition(" ")
    token = token.strip()
    if scheme.lower() != "bearer" or not token:
        raise _unauthorized("Authorization token required")

    # Development only: same mock admin as the Go AuthMiddleware.
    if is_dev_mode(settings) and token.startswith(MOCK_DEV_TOKEN_PREFIX):
        return CurrentUser(user_id="dev_user", roles=["admin"], name="Developer")

    if not settings.jwt_secret:
        raise _unauthorized("Invalid token")

    try:
        claims = jwt.decode(
            token,
            settings.jwt_secret,
            algorithms=[settings.jwt_algorithm],
            issuer=settings.jwt_issuer,
            options={"require_exp": True},
        )
    except ExpiredSignatureError:
        raise _unauthorized("Token expired")
    except JWTError:
        raise _unauthorized("Invalid token")

    if claims.get("token_type") != "access":
        raise _unauthorized("Invalid token type")

    user_id = claims.get("user_id")
    if not user_id:
        raise _unauthorized("Invalid token")

    # Same as the Go AuthMiddleware: the session must still exist, and a Redis
    # failure fails closed rather than letting logged-out tokens through.
    token_id = claims.get("token_id")
    if not token_id:
        raise _unauthorized("Invalid token")
    try:
        if not session_exists(settings, token_id):
            raise _unauthorized("Session not found or expired")
    except redis.RedisError:
        raise _unauthorized("Session not found or expired")

    return CurrentUser(
        user_id=user_id,
        roles=list(claims.get("roles") or []),
        employee_id=claims.get("employee_id") or 0,
        name=claims.get("name") or "",
    )


def user_has_any_permission(db: Session, user_id: str, codes: List[str]) -> bool:
    """Same lookup as the Go Repository.GetUserPermissions, narrowed to `codes`."""
    row = db.execute(
        text(
            """
            SELECT 1
            FROM permissions p
            JOIN role_permissions rp ON p.id = rp.permission_id
            JOIN user_roles ur ON rp.role_id = ur.role_id
            WHERE ur.user_id = :user_id AND p.code = ANY(:codes)
            LIMIT 1
            """
        ),
        {"user_id": user_id, "codes": list(codes)},
    ).first()
    return row is not None


def require_permission(*codes: str) -> Callable[..., CurrentUser]:
    """Dependency factory: the user must hold at least one of `codes` (admin always passes)."""

    def dependency(
        user: CurrentUser = Depends(get_current_user),
        db: Session = Depends(get_db),
    ) -> CurrentUser:
        if user.is_admin:
            return user
        if not user_has_any_permission(db, user.user_id, list(codes)):
            raise HTTPException(status_code=status.HTTP_403_FORBIDDEN, detail="Insufficient permissions")
        return user

    return dependency
