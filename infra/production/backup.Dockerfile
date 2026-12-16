# Резервные копии: pg_dump той же версии, что и база, шифрование age, rclone.
FROM postgres:18-alpine
RUN apk add --no-cache age rclone
COPY --chmod=755 infra/production/backup/backup.sh /usr/local/bin/backup
COPY --chmod=755 infra/production/backup/restore.sh /usr/local/bin/restore
ENTRYPOINT ["backup"]
