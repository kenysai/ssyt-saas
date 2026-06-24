pipeline {
    agent any

    environment {
        COMPOSE_FILE = 'docker-compose.prod.yml'
    }

    triggers {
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
                withCredentials([file(credentialsId: 'ssyt-saas-env', variable: 'ENV_FILE')]) {
                    sh 'cp $ENV_FILE .env'
                }
            }
        }

        stage('Build Images') {
            steps {
                sh 'docker-compose -f $COMPOSE_FILE build --no-cache'
            }
        }

        stage('Deploy') {
            steps {
                sh 'docker-compose -f $COMPOSE_FILE down --remove-orphans || true'
                sh 'docker rm -f dgt-postgres dgt-redis dgt-backend dgt-frontend dgt-reporting 2>/dev/null || true'
                sh 'docker-compose -f $COMPOSE_FILE up -d'
            }
        }

        stage('Init Admin') {
            steps {
                sh '''
                    sleep 10
                    docker exec dgt-backend ./create_admin || true
                '''
            }
        }

        stage('Health Check') {
            steps {
                sh '''
                    sleep 15
                    docker-compose -f docker-compose.prod.yml ps
                    curl -f http://host.docker.internal/health || exit 1
                '''
            }
        }
    }

    post {
        failure {
            sh 'docker-compose -f $COMPOSE_FILE logs --tail=100'
        }
        success {
            echo 'Deploy succeeded.'
        }
    }
}
