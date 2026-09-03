pipeline {
    agent any

    environment {
        COMPOSE_FILE = 'docker-compose.prod.yml'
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
                sh 'docker compose -f $COMPOSE_FILE build --no-cache'
            }
        }

        stage('Deploy') {
            steps {
                sh 'docker compose -f $COMPOSE_FILE down --remove-orphans || true'
                sh 'docker rm -f dgt-postgres dgt-redis dgt-backend dgt-frontend dgt-reporting 2>/dev/null || true'
                sh 'docker compose -f $COMPOSE_FILE up -d'
            }
        }

        stage('Init Admin') {
            steps {
                sh '''
                    echo "Waiting for backend container to exist..."
                    for i in $(seq 1 12); do
                        if docker ps --format "{{.Names}}" | grep -q "^dgt-backend$"; then
                            echo "Backend container found, running create_admin..."
                            docker exec dgt-backend ./create_admin || true
                            exit 0
                        fi
                        sleep 5
                    done
                    echo "Backend container not found after 60s, skipping create_admin"
                '''
            }
        }

        stage('Health Check') {
            steps {
                sh '''
                    echo "Waiting for postgres healthcheck and backend startup (60s)..."
                    sleep 60
                    echo "Starting health check polling..."
                    for i in $(seq 1 12); do
                        if docker exec dgt-backend curl -sf http://localhost:8080/health > /dev/null 2>&1; then
                            echo "Backend healthy after $((60 + i * 5))s total"
                            docker compose -f docker-compose.prod.yml ps
                            exit 0
                        fi
                        echo "Attempt $i/12 - not ready yet, sleeping 5s..."
                        sleep 5
                    done
                    echo "Health check failed after 120s total (60s initial + 12×5s polling)"
                    docker compose -f docker-compose.prod.yml ps
                    docker compose -f docker-compose.prod.yml logs --tail=50 backend
                    exit 1
                '''
            }
        }
    }

    post {
        failure {
            sh 'docker compose -f $COMPOSE_FILE logs --tail=100'
        }
        success {
            echo 'Deploy succeeded.'
        }
    }
}
