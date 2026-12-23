# Jenkinsfile Runner, the Jenkins project's own image of a Jenkins that runs one
# Jenkinsfile and ends, as pushed on 2022-07-29. It holds no git, so it stands on
# the project's image of the server, and keeps the Jenkins, the plugins and the
# Java it came with.
FROM jenkins/jenkinsfile-runner@sha256:1510739cb658772e733899a56e7ababb44cc113ee7fa22ec915c5fd0e7bff7a2 AS runner
FROM jenkins/jenkins@sha256:161ec15b027ea80911256552191034bf2aaede1aa39dd06ca1fef60d9b585be5
USER root
COPY --from=runner /app /app
COPY --from=runner /usr/share/jenkins/ref /usr/share/jenkins/ref
COPY --from=runner /opt/java/openjdk /opt/java/openjdk
ENV JAVA_HOME=/opt/java/openjdk
ENTRYPOINT ["/app/bin/jenkinsfile-runner-launcher"]
