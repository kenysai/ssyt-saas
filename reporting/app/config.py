from pydantic import AliasChoices, Field
from pydantic_settings import BaseSettings
from functools import lru_cache
import os


def _validate_required_env_vars():
    """Validate that required environment variables are set at startup."""
    required = ["POSTGRES_USER", "POSTGRES_PASSWORD"]
    missing = [var for var in required if not os.getenv(var)]

    if missing:
        raise RuntimeError(
            f"Missing required environment variables: {', '.join(missing)}. "
            f"Set these via .env file or environment. "
            f"For DATABASE_URL, either set it directly or set POSTGRES_USER, POSTGRES_PASSWORD, and POSTGRES_DB."
        )


class Settings(BaseSettings):
    # App settings
    app_name: str = "DGT Reporting Service"
    app_version: str = "1.0.0"
    debug: bool = False

    # Database — use DATABASE_URL from env, fallback to constructing from POSTGRES_* vars
    # SECURITY: No hardcoded credentials; all values must come from environment
    database_url: str = os.getenv("DATABASE_URL") or (
        f"postgresql://{os.getenv('POSTGRES_USER')}:"
        f"{os.getenv('POSTGRES_PASSWORD')}@"
        f"{os.getenv('POSTGRES_HOST', 'localhost')}:"
        f"{os.getenv('POSTGRES_PORT', '5432')}/"
        f"{os.getenv('POSTGRES_DB', 'dgt_saas')}"
    )

    # Redis
    redis_url: str = "redis://localhost:6379/1"
    # Where the Go backend stores login sessions (auth:session:<token_id>).
    # Falls back to redis_url, which in production is the same shared DB.
    session_redis_url: str = ""

    # Mirrors the Go backend: unset APP_ENV means production, so dev-only
    # behaviour (mock-dev-token) is never enabled by accident.
    app_env: str = "production"

    # JWT — must be the same HS256 secret the Go backend signs tokens with.
    # docker-compose passes JWT_SECRET; .env / .env.production use the Go
    # backend's JWT_SECRET_KEY name, so accept either.
    jwt_secret: str = Field(default="", validation_alias=AliasChoices("JWT_SECRET", "JWT_SECRET_KEY"))
    jwt_algorithm: str = "HS256"
    jwt_issuer: str = "dgt-saas"

    # CORS
    cors_origins: list[str] = ["*"]

    # Backend API
    backend_url: str = "http://localhost:38010"

    # Export settings
    export_dir: str = "/tmp/exports"

    # AI (OpenAI-compatible) — leave ai_api_key empty to use the local fallback
    # summary instead of calling out to the provider.
    ai_api_key: str = ""
    ai_base_url: str = "https://api.openai.com/v1"
    ai_model: str = "gpt-4o"

    class Config:
        # Load root .env (ignored if not found — Docker injects vars directly).
        env_file = "../.env"
        env_file_encoding = "utf-8"
        extra = "ignore"


@lru_cache()
def get_settings() -> Settings:
    _validate_required_env_vars()
    return Settings()
