from pydantic_settings import BaseSettings
from functools import lru_cache


class Settings(BaseSettings):
    # App settings
    app_name: str = "DGT Reporting Service"
    app_version: str = "1.0.0"
    debug: bool = False

    # Database
    database_url: str = "postgresql://dgt:dgt123@localhost:5432/dgt_saas"

    # Redis
    redis_url: str = "redis://localhost:6379/1"

    # JWT
    jwt_secret: str = "your-secret-key"
    jwt_algorithm: str = "HS256"
    jwt_expire_minutes: int = 60

    # CORS
    cors_origins: list[str] = ["*"]

    # Backend API
    backend_url: str = "http://localhost:8080"

    # Export settings
    export_dir: str = "/tmp/exports"

    # DeepSeek (OpenAI-compatible) — leave deepseek_api_key empty to use the
    # local fallback summary instead of calling out to the provider.
    deepseek_api_key: str = ""
    deepseek_base_url: str = "https://api.deepseek.com/v1"
    deepseek_model: str = "deepseek-chat"

    class Config:
        env_file = ".env"
        env_file_encoding = "utf-8"


@lru_cache()
def get_settings() -> Settings:
    return Settings()
