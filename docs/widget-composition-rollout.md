# Widget composition rollout

Status: Accepted (2026-12-04). Owner: display application maintainer.

Decision: retain flat v1 configurations and existing business widgets; introduce bounded v2 grid containers using composition, not inheritance. A recursive renderer shares editor/public output. Alternative: fixed editable parts alone, rejected because it cannot represent nested widgets. Limits: 32 total nodes, four node levels and a 32 KiB request. Room ownership remains explicit on each widget; authorization and public booking privacy do not change. Cost: recursive validation/rendering and one backup row per device that first saves v2.

Apply migration `00009_display_config_backup.sql` before deploying the backend. No existing display configuration is migrated. The first version 2 save stores the previous raw configuration in `display_config_backups.display_config` in the same transaction; later saves retain that backup. Legacy version 1 saves cannot overwrite version 2 configurations and return HTTP 409.

Deploy the v2-capable backend to every instance before exposing the new editor; do not mix legacy writers with tree configurations. Owner: display application maintainer. No backfill or timed cleanup is required: backups remain bounded to one original configuration per device and cascade on permanent device deletion. Verify save/load/clone/public-display checks and backup row counts before rollout; abort on HTTP 500, missing rooms or changed rendering.

Prefer rolling forward or rolling back to a binary that still reads v2. A legacy-binary rollback requires explicit operator approval: snapshot the current database, retain all current v2 configurations, then restore affected devices' original `display_config` from `display_config_backups` using a reviewed transaction. Restoring v1 discards later edits unless separately retained. Cloned v2 devices may have no v1 backup and need an operator-chosen fallback; never silently flatten them. The down migration removes the backup table and its contents; do not run it before backups have been safely retained.
