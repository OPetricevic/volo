# Backup and restore (staging / production database)

The OracleHost platform backs up **every** native PostgreSQL database nightly (a systemd timer runs
`oracle-postgres-backup.sh`). Volo does not need its own backup job, but you should know what that
gives you and prove it works.

## What exists

- One directory per run under `/var/backups/apps/postgres/<UTC timestamp>/`, containing
  `<db>.dump` (custom format `pg_dump`), `globals.sql.gz`, `databases.txt` and `SHA256SUMS`.
- Retention is **60 days**. Directories are root-only (`0750`).
- Volo's databases are included automatically (`volo_dev` for staging, `volo` for production).

## Known gaps

- **Same disk.** Backups live on the same VM as the database, so a lost or corrupted disk loses both.
  Copy them off the host (object storage or another machine) before relying on this for production.
- **Daily granularity.** Up to 24 hours of writes can be lost. Fine for command history, worth
  revisiting if accounts and synced data become important.
- Retention deletes by directory age, so a long gap in runs would shrink what is kept.

## Restore drill (non-destructive)

Run this after any platform change and before launch. It restores the latest backup into a throwaway
database and compares it with the live one; it never touches the real database.

```bash
B=/var/backups/apps/postgres/$(sudo ls -1 /var/backups/apps/postgres | tail -1)
sudo sh -c "cd $B && sha256sum -c SHA256SUMS"             # every line must say OK
sudo -u postgres createdb volo_restore_drill
sudo cat $B/volo_dev.dump | sudo -u postgres pg_restore --no-owner --exit-on-error -d volo_restore_drill
sudo -u postgres psql -d volo_restore_drill -c "select version from schema_migrations order by 1"
sudo -u postgres psql -d volo_restore_drill -c "select count(*) from users"
sudo -u postgres dropdb volo_restore_drill                # clean up
```

Expect the same migrations as the live database and equal-or-lower row counts (the backup is older).

**Last drill: 2026-11-29, staging.** Checksums OK, restore completed with no errors, all 3 migrations
and every table present, scratch database dropped.

## Restoring for real

1. Stop writes: stop the API (`docker compose stop` in the app directory) so nothing lands mid-restore.
2. Restore into a **new** database first, check it, then swap names, or restore over the live one:
   `sudo -u postgres pg_restore --clean --if-exists --no-owner -d <db> <db>.dump`.
3. Start the API. With `VOLO_AUTO_MIGRATE=true` it applies any newer migrations on boot.
4. Run the smoke test against the environment (`go run ./cmd/smoke -url https://<api> ...`).
