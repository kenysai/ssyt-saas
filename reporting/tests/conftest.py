import os

# Must be set before app modules are imported (config/database read env at import).
os.environ.setdefault("POSTGRES_USER", "test")
os.environ.setdefault("POSTGRES_PASSWORD", "test")
os.environ["APP_ENV"] = "production"
os.environ["JWT_SECRET"] = "test-secret"
os.environ["EXPORT_DIR"] = os.path.join(os.path.dirname(__file__), ".exports")
