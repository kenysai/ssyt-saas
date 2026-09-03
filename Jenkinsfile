pipeline {
    agent any

    environment {
        COMPOSE_FILE = 'docker-compose.prod.yml'
        BACKUP_TAG = "${BUILD_NUMBER}"
    }

    triggers {
        // Webhook trigger from Codeup (Aliyun) — configure in Codeup repo → Webhooks → Jenkins
        // Fallback: poll every 5 min in case webhook delivery fails
        pollSCM('H/5 * * * *')
    }

    stages {
        stage('Checkout') {
            steps {
                checkout scm
            }
        }

        stage('Prepare Env') {
            steps {
                withCredentials([file(credentialsId: '4926ec5b-82ee-4c47-bf8f-1a7d71aaa7b0', variable: 'ENV_FILE')]) {
                    sh 'cp $ENV_FILE .env.production'
                }
            }
        }

        stage('Build Images') {
            steps {
                sh '''
                    echo "Building images (forcing rebuild to ensure latest code)..."
                    docker compose -f $COMPOSE_FILE build --pull
                '''
            }
        }

        stage('Backup Current') {
            steps {
                sh '''
                    echo "Backing up current images as backup-${BACKUP_TAG}..."
                    docker tag dgt-saas-backend:latest dgt-saas-backend:backup-${BACKUP_TAG} 2>/dev/null || echo "No existing backend image to backup"
                    docker tag dgt-saas-frontend:latest dgt-saas-frontend:backup-${BACKUP_TAG} 2>/dev/null || echo "No existing frontend image to backup"
                    docker tag dgt-saas-reporting:latest dgt-saas-reporting:backup-${BACKUP_TAG} 2>/dev/null || echo "No existing reporting image to backup"
                '''
            }
        }

        stage('Deploy Services') {
            steps {
                sh '''
                    echo "Ensuring postgres and redis are running..."
                    docker compose -f $COMPOSE_FILE up -d postgres redis

                    echo "Waiting for postgres to be ready..."
                    for i in $(seq 1 6); do
                        if docker exec dgt-postgres pg_isready -U dgt > /dev/null 2>&1; then
                            echo "✓ Postgres ready"
                            break
                        fi
                        echo "  Waiting for postgres... ($i/6)"
                        sleep 5
                    done

                    echo "Syncing postgres password with .env.production..."
                    set +x  # Disable command echoing to hide password
                    EXPECTED_PASSWORD=$(grep "^POSTGRES_PASSWORD=" .env.production | cut -d'=' -f2)
                    printf "ALTER USER dgt WITH PASSWORD :'pw';" | \
                        docker exec -i dgt-postgres psql -U dgt -d dgt_saas -v pw="$EXPECTED_PASSWORD" -f - > /dev/null 2>&1 || \
                        echo "Password already synced or first initialization"
                    set -x  # Re-enable command echoing

                    echo "Restarting application containers (backend, frontend, reporting)..."
                    docker compose -f $COMPOSE_FILE up -d --no-deps --force-recreate backend frontend reporting

                    echo "Waiting for backend startup (30s)..."
                    sleep 30
                '''
            }
        }

        stage('Health Check') {
            steps {
                timeout(time: 3, unit: 'MINUTES') {
                    sh '''
                        echo "Starting backend health check (max 3 minutes)..."
                        for i in $(seq 1 36); do
                            if docker exec dgt-backend curl -sf http://localhost:8080/health > /dev/null 2>&1; then
                                echo "✓ Backend healthy after $((i * 5))s"
                                docker compose -f $COMPOSE_FILE ps
                                exit 0
                            fi
                            echo "  Attempt $i/36 - waiting..."
                            sleep 5
                        done
                        echo "✗ Health check timeout after 180s"
                        exit 1
                    '''
                }
            }
        }

        stage('Init Admin') {
            steps {
                sh '''
                    echo "Creating default admin user..."
                    docker exec dgt-backend ./create_admin || echo "Admin already exists or creation skipped"
                '''
            }
        }

        stage('Smoke Test') {
            steps {
                sh '''
                    echo "Running smoke tests..."
                    docker exec dgt-backend curl -sf http://localhost:8080/api/ping || exit 1
                    echo "✓ Smoke tests passed"
                '''
            }
        }
    }

    post {
        failure {
            script {
                echo "✗ Deploy failed - Rolling back to backup-${BACKUP_TAG}..."
                sh '''
                    docker compose -f $COMPOSE_FILE logs --tail=100

                    # Rollback to backup images
                    if docker images | grep -q "dgt-saas-backend.*backup-${BACKUP_TAG}"; then
                        docker tag dgt-saas-backend:backup-${BACKUP_TAG} dgt-saas-backend:latest
                        docker tag dgt-saas-frontend:backup-${BACKUP_TAG} dgt-saas-frontend:latest
                        docker tag dgt-saas-reporting:backup-${BACKUP_TAG} dgt-saas-reporting:latest

                        docker compose -f $COMPOSE_FILE up -d --no-deps --force-recreate backend frontend reporting
                        echo "✓ Rollback completed"
                    else
                        echo "⚠ No backup found, rollback skipped"
                    fi
                '''
            }
        }
        success {
            sh '''
                echo "✓ Deploy succeeded - Build #${BUILD_NUMBER}"

                # Clean up old backups (keep last 3)
                docker images --format "{{.Repository}}:{{.Tag}}" | grep "dgt-saas.*backup-" | \
                    sed 's/.*backup-//' | sort -rn | tail -n +4 | while read build_num; do
                        echo "Cleaning backup-${build_num}..."
                        docker rmi dgt-saas-backend:backup-${build_num} 2>/dev/null || true
                        docker rmi dgt-saas-frontend:backup-${build_num} 2>/dev/null || true
                        docker rmi dgt-saas-reporting:backup-${build_num} 2>/dev/null || true
                    done
            '''
        }
        always {
            sh 'docker system prune -f --volumes=false || true'
        }
    }
}
