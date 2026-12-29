#!/usr/bin/env python3
"""Report SeaTrain's root filesystem usage to the journal and Ops events."""
import argparse
import os
import subprocess


PSQL = [
    'docker', 'exec', '-i', 'sub2api2-postgres', 'sh', '-c',
    'exec psql -X -qAt -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"',
]
DIMENSIONS = '{"source":"seatrain.disk_alert","mount":"/"}'
PRIORITY = {'OK': 5, 'P1': 4, 'P0': 2}


def root_percent():
    # df rounds up and excludes blocks reserved for privileged processes.
    fs = os.statvfs('/')
    used = fs.f_blocks - fs.f_bfree
    total = used + fs.f_bavail
    if used < 0 or total <= 0:
        raise ValueError('Invalid root filesystem counters')
    return (100 * used + total - 1) // total


def classify(percent):
    if type(percent) is not int or percent < 0:
        raise ValueError('Invalid usage')
    if percent >= 85:
        return 'P0', 85
    if percent >= 80:
        return 'P1', 80
    return 'OK', 0


def event_sql(percent):
    severity, threshold = classify(percent)
    # Both Go readers coalesce NULL rule_id to 0. No synthetic rule is needed.
    # Serialize overlapping runs before reading the currently firing event.
    return f"""
BEGIN ISOLATION LEVEL READ COMMITTED;
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '5s';
SELECT pg_advisory_xact_lock(hashtext('seatrain.disk_alert'), hashtext('/'));
WITH active AS (
    SELECT id, severity FROM public.ops_alert_events
    WHERE rule_id IS NULL AND status = 'firing'
      AND dimensions = '{DIMENSIONS}'::jsonb
    FOR UPDATE
), closed AS (
    UPDATE public.ops_alert_events e SET status = 'resolved', resolved_at = now()
    FROM active a
    WHERE e.id = a.id AND ('{severity}' = 'OK' OR a.severity <> '{severity}')
    RETURNING e.id
), refreshed AS (
    UPDATE public.ops_alert_events e SET metric_value = {percent}
    FROM active a
    WHERE e.id = a.id AND '{severity}' <> 'OK' AND a.severity = '{severity}'
      AND e.metric_value IS DISTINCT FROM {percent}
), opened AS (
    INSERT INTO public.ops_alert_events
        (rule_id, severity, status, title, description, metric_value,
         threshold_value, dimensions, email_sent)
    SELECT NULL, '{severity}', 'firing', '海上列车根分区使用率达到 {threshold}%',
           '请检查主机根分区 / 的剩余空间。使用率低于 80% 后自动结案。',
           {percent}, {threshold}, '{DIMENSIONS}'::jsonb, false
    WHERE '{severity}' <> 'OK'
      AND NOT EXISTS (SELECT 1 FROM active WHERE severity = '{severity}')
    RETURNING id
)
SELECT CASE
    WHEN EXISTS (SELECT 1 FROM opened) THEN 'firing'
    WHEN EXISTS (SELECT 1 FROM closed) THEN 'resolved'
    ELSE 'steady' END;
COMMIT;
"""


def reconcile(percent):
    result = subprocess.run(PSQL, input=event_sql(percent), capture_output=True,
                            encoding='utf-8', timeout=15, check=True)
    action = result.stdout.strip()
    if action not in ('steady', 'firing', 'resolved'):
        raise ValueError('Unexpected Ops response')
    return action


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument('--apply', action='store_true', help='Maintain Ops events for /')
    args = parser.parse_args(argv)
    try:
        percent = root_percent()
        severity, _ = classify(percent)
    except (OSError, ValueError):
        print('<3>disk_alert mount=/ filesystem counters unavailable')
        return 1
    sample = f'disk_alert mount=/ used={percent}% level={severity}'
    if not args.apply:
        print(f'<6>{sample} dry-run')
        return 0
    try:
        action = reconcile(percent)
    except (OSError, ValueError, subprocess.SubprocessError):
        # Never forward psql diagnostics or the container's environment.
        print(f'<{min(3, PRIORITY[severity])}>{sample} Ops reconciliation failed')
        return 1
    if action != 'steady':
        print(f'<{PRIORITY[severity]}>{sample} action={action}')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
