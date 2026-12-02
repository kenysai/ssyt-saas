// DingTalk notifications. The robot itself (webhook, 加签/keyword, which chats it posts to) is configured in
// Manage Jenkins > System > 钉钉; the step is `dingtalk` (all lowercase — the name the installed plugin registers) and
// its `robot` is the 机器人ID. Everything here is best effort: a missing robot, an uninstalled plugin or a DingTalk
// outage must never turn a good deploy into a failed build. The catch is Throwable on purpose: an unknown step throws
// a java.lang.Error (NoSuchMethodError), which catch(Exception) lets through.
def dingTalkNotify(String title, List<String> lines) {
    try {
        dingtalk(robot: '9c7b63b7-d293-44fb-bee8-e315b26f929d', type: 'MARKDOWN', title: title, text: lines)
    } catch (Throwable e) {
        echo "DingTalk notification skipped (step 'dingtalk', robot 9c7b63b7-d293-44fb-bee8-e315b26f929d in Manage Jenkins > System > 钉钉): ${e}"
    }
}

// The short commit subject, for the message: what was deployed (or failed to deploy).
def gitSubject() {
    try {
        return sh(returnStdout: true, script: 'git log -1 --pretty=%s').trim()
    } catch (Throwable e) {
        return ''
    }
}

// Jenkins reports BUILD_URL from its own Jenkins URL, which on this host is the container address
// (http://localhost:8090): a phone tapping the link opens its own localhost and nothing happens. JENKINS_PUBLIC_URL
// — Manage Jenkins > System > Global properties > Environment variables, e.g. http://192.168.1.10:8090 — is the
// address people actually use; the job/build path is taken from BUILD_URL. Without it a loopback address is left out
// of the message rather than shipped as a link that cannot open.
def buildUrl() {
    String url = (env.BUILD_URL ?: '').trim()
    if (url.isEmpty()) return ''
    String base = (env.JENKINS_PUBLIC_URL ?: '').trim()
    if (!base.isEmpty()) {
        def m = url =~ /^[a-zA-Z][a-zA-Z0-9+.\-]*:\/\/[^\/]+(\/.*)$/
        if (m.matches()) return base.replaceAll('/+$', '') + m.group(1)
    }
    return url ==~ /^https?:\/\/(localhost|127\.0\.0\.1|\[::1\])(:\d+)?(\/.*)?$/ ? '' : url
}

// The body every notification shares: which job/build, from which branch and commit, how long, and the way in.
def buildMessage(String headline, List<String> extra = []) {
    List<String> lines = [
        "### ${headline}",
        "- 项目: ${env.JOB_NAME} #${env.BUILD_NUMBER}",
        "- 分支: ${env.GIT_BRANCH ?: 'unknown'}",
        "- 提交: ${env.GIT_COMMIT ? env.GIT_COMMIT.take(8) : 'unknown'} ${gitSubject()}".trim(),
        "- 耗时: ${currentBuild.durationString.replace(' and counting', '')}"
    ]
    lines.addAll(extra)
    String url = buildUrl()
    echo(url ? "DingTalk 构建链接: ${url}" : 'DingTalk 构建链接: BUILD_URL 不可从外部访问（设置 JENKINS_PUBLIC_URL 后可附上链接）')
    if (url) lines.add("- [查看构建](${url})")
    return lines
}

pipeline {
    agent any

    options {
        // Prevent concurrent builds (avoids workspace@2, @3 duplication)
        disableConcurrentBuilds()
        // Includes the isolated test gate before deployment.
        timeout(time: 90, unit: 'MINUTES')
    }

    environment {
        COMPOSE_FILE = 'docker-compose.prod.yml'
        BACKUP_TAG = "${BUILD_NUMBER}"
        // Pin the compose project name. It normally defaults to the workspace
        // directory name, which decides both the image prefix
        // (<project>-backend) and the volume prefix (<project>_postgres_data).
        // Must stay 'ssyt-saas' — changing it would point at fresh, empty volumes.
        COMPOSE_PROJECT_NAME = 'ssyt-saas'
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

        stage('Test Gate') {
            steps {
                // The launcher needs Docker/Compose, not host Go/Node/browser installations.
                sh 'bash scripts/ci-test.sh'
            }
        }

        // The pipeline has started and the commit is known: say so before the test gate spends its minutes, so the
        // room knows a build is running and not only how it ended.
        stage('Notify Build Start') {
            steps {
                script {
                    dingTalkNotify("🔔 开始构建: ${env.JOB_NAME} #${env.BUILD_NUMBER}",
                        buildMessage('开始构建', ['- 阶段: 测试门禁 (Test Gate)']))
                }
            }
        }

        // The gate passed, so the deployment is really starting: tell the room before anything is built or replaced.
        stage('Notify Deploy Start') {
            steps {
                script {
                    dingTalkNotify("🚀 开始部署: ${env.JOB_NAME} #${env.BUILD_NUMBER}",
                        buildMessage('开始部署', ['- 状态: 部署中（测试已通过）']))
                }
            }
        }

        stage('Prepare Env') {
            steps {
                withCredentials([file(credentialsId: '4926ec5b-82ee-4c47-bf8f-1a7d71aaa7b0', variable: 'ENV_FILE')]) {
                    sh 'cp $ENV_FILE .env.production'
                }
            }
        }

        stage('Verify DB Credentials') {
            steps {
                sh '''
                    echo "Verifying .env.production credentials against the live database..."

                    if ! docker ps --format '{{.Names}}' | grep -qx dgt-postgres; then
                        echo "⚠ dgt-postgres is not running — skipping check (first deploy?)"
                        exit 0
                    fi

                    # Connect over the docker network hostname so scram-sha-256 is
                    # enforced. Connecting via localhost inside the container hits
                    # the image's default trust rule and accepts ANY password,
                    # which makes it useless as a credential check.
                    set +x
                    DB_URL=$(grep '^DATABASE_URL=' .env.production | cut -d= -f2-)
                    if [ -z "$DB_URL" ]; then
                        echo "✗ DATABASE_URL missing from .env.production"
                        exit 1
                    fi
                    if docker exec dgt-postgres psql "$DB_URL" -c 'select 1;' > /dev/null 2>&1; then
                        set -x
                        echo "✓ Credentials in .env.production match the database"
                    else
                        set -x
                        echo "✗ DATABASE_URL in .env.production cannot authenticate against dgt-postgres."
                        echo ""
                        echo "  The .env.production used by this build comes from the Jenkins"
                        echo "  credential (Secret file, id 4926ec5b-82ee-4c47-bf8f-1a7d71aaa7b0)."
                        echo "  Either that credential is stale, or the database password was"
                        echo "  changed without updating it."
                        echo ""
                        echo "  Fix: Manage Jenkins > Credentials > update that Secret file with a"
                        echo "  .env.production whose password matches the database, then rebuild."
                        echo "  See doc/postgresql-password-maintenance.md"
                        exit 1
                    fi
                '''
            }
        }

        // This stage must stay in front of Build Images. `docker compose build` retags
        // <project>-backend:latest, so a backup taken after the build tags the image this build is
        // about to deploy — and the rollback in post.failure would restore the very image that failed.
        // Tagging before the build is what makes backup-<n> the image that is running now.
        stage('Backup Current') {
            steps {
                sh '''
                    echo "Backing up the images deployed now as backup-${BACKUP_TAG}..."
                    for svc in backend frontend; do
                        if docker tag ${COMPOSE_PROJECT_NAME}-${svc}:latest ${COMPOSE_PROJECT_NAME}-${svc}:backup-${BACKUP_TAG} 2>/dev/null; then
                            echo "  ✓ ${svc}"
                        else
                            echo "  ⚠ ${svc}: no existing image to back up"
                        fi
                    done
                '''
            }
        }

        stage('Build Images') {
            steps {
                sh '''
                    echo "Building images (forcing rebuild to ensure latest code)..."
                    # Docker Hub is flaky from this host: metadata requests time out even though
                    # the images are cached locally. Fall back to those cached base images so a
                    # registry outage does not block the deploy.
                    docker compose -f $COMPOSE_FILE build --pull || {
                        echo "⚠ Could not refresh base images from the registry; rebuilding with the images already on this host..."
                        docker compose -f $COMPOSE_FILE build
                    }
                '''
            }
        }

        stage('Backup Database') {
            steps {
                sh 'sh scripts/backup-production-db.sh'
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

                    echo "Restarting application containers (backend, frontend)..."
                    docker compose -f $COMPOSE_FILE up -d --no-deps --force-recreate backend frontend

                    echo "Waiting for backend startup (30s)..."
                    sleep 30
                '''
            }
        }

        stage('Health Check') {
            steps {
                // Outer timeout is a safety net only — it must stay comfortably
                // above the loop budget below, otherwise it cancels the step
                // before the diagnostics get a chance to print.
                timeout(time: 5, unit: 'MINUTES') {
                    sh '''
                        echo "Starting backend health check (max 150s)..."
                        for i in $(seq 1 30); do
                            if docker exec dgt-backend curl -sf http://localhost:8080/ready > /dev/null 2>&1; then
                                echo "✓ Backend healthy after $((i * 5))s"
                                docker compose -f $COMPOSE_FILE ps
                                exit 0
                            fi
                            echo "  Attempt $i/30 - waiting..."
                            sleep 5
                        done

                        echo "✗ Health check timeout after 150s"
                        echo "===== backend logs (last 40 lines) ====="
                        docker logs dgt-backend --tail=40 2>&1 || echo "(container not available)"
                        echo "===== container status ====="
                        docker compose -f $COMPOSE_FILE ps -a || true
                        exit 1
                    '''
                }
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
                echo "✗ Deploy failed"
                sh '''
                    echo "===== backend logs (last 60 lines) ====="
                    docker logs dgt-backend --tail=60 2>&1 || echo "(backend container not available)"

                    echo "===== container status ====="
                    docker compose -f $COMPOSE_FILE ps -a || true

                    # Rollback to backup images (only if this build actually made one)
                    if docker image inspect ${COMPOSE_PROJECT_NAME}-backend:backup-${BACKUP_TAG} > /dev/null 2>&1; then
                        echo "===== rolling back to backup-${BACKUP_TAG} ====="
                        for svc in backend frontend; do
                            docker tag ${COMPOSE_PROJECT_NAME}-${svc}:backup-${BACKUP_TAG} ${COMPOSE_PROJECT_NAME}-${svc}:latest 2>/dev/null || true
                        done
                        docker compose -f $COMPOSE_FILE up -d --no-deps --force-recreate backend frontend
                        if ! docker exec dgt-backend curl --retry 12 --retry-delay 5 --retry-connrefused -fsS http://localhost:8080/ready; then
                            echo "Rollback is not ready. Restore the pre-deploy database backup in a maintenance window."
                            exit 1
                        fi
                        echo "Rollback readiness verified"
                    else
                        echo "⚠ No backup-${BACKUP_TAG} image found, rollback skipped"
                    fi
                '''
                dingTalkNotify("❌ 部署失败: ${env.JOB_NAME} #${env.BUILD_NUMBER}",
                    buildMessage('部署失败', [
                        "- 结果: ${currentBuild.currentResult}",
                        "- 回滚: 已尝试恢复到 backup-${env.BACKUP_TAG}，结果见构建日志"
                    ]))
            }
        }
        success {
            sh '''
                echo "✓ Deploy succeeded - Build #${BUILD_NUMBER}"

                # Clean up old backups (keep the 3 most recent build numbers)
                docker images --format "{{.Repository}}:{{.Tag}}" \
                    | grep "^${COMPOSE_PROJECT_NAME}-backend:backup-" \
                    | sed 's/.*backup-//' | sort -rn | tail -n +4 | while read build_num; do
                        echo "Cleaning backup-${build_num}..."
                        for svc in backend frontend; do
                            docker rmi ${COMPOSE_PROJECT_NAME}-${svc}:backup-${build_num} 2>/dev/null || true
                        done
                    done
            '''
            script {
                dingTalkNotify("✅ 部署成功: ${env.JOB_NAME} #${env.BUILD_NUMBER}",
                    buildMessage('部署成功', ["- 结果: ${currentBuild.currentResult}"]))
            }
        }
        aborted {
            script {
                dingTalkNotify("⏹ 构建被中止: ${env.JOB_NAME} #${env.BUILD_NUMBER}",
                    buildMessage('构建被中止（超时或被取消）', ["- 结果: ${currentBuild.currentResult}"]))
            }
        }
        always {
            archiveArtifacts artifacts: '.local/ci-artifacts/**/*', allowEmptyArchive: true
            // Preserve build caches; clean them separately under a disk retention policy.
        }
    }
}
