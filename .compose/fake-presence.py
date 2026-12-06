#!/usr/bin/env python3
"""Disposable presence source. Synthetic data only; never deploy publicly."""
import argparse
import json
from datetime import date
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit


def response_for(path):
    url = urlsplit(path)
    query = parse_qs(url.query, keep_blank_values=True)
    if url.path != '/attendance':
        return 404, {'error': 'not found'}
    if set(query) != {'id', 'date'} or any(len(values) != 1 for values in query.values()):
        return 400, {'error': 'supply one id and one date'}
    employee_id, day = query['id'][0], query['date'][0]
    try:
        if date.fromisoformat(day).isoformat() != day or not employee_id:
            raise ValueError
    except ValueError:
        return 400, {'error': 'invalid id or YYYY-MM-DD date'}
    if employee_id == '003':
        return 503, {'error': 'simulated source failure'}
    if employee_id == '004':
        return 200, {'times': None}
    if employee_id == '001':
        return 200, {'times': [f'{day}T08:00:00+07:00', f'{day}T17:00:00+07:00']}
    return 200, {'times': []}


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        status, payload = response_for(self.path)
        body = json.dumps(payload).encode()
        self.send_response(status)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Cache-Control', 'no-store')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass  # Do not log employee IDs or query parameters.


def self_test():
    assert response_for('/attendance?id=001&date=2026-12-06') == (200, {'times': ['2026-12-06T08:00:00+07:00', '2026-12-06T17:00:00+07:00']})
    assert response_for('/attendance?id=002&date=2026-12-06') == (200, {'times': []})
    assert response_for('/attendance?id=003&date=2026-12-06')[0] == 503
    assert response_for('/attendance?id=004&date=2026-12-06') == (200, {'times': None})
    for path in ['/attendance', '/attendance?id=001&date=bad', '/attendance?id=001&date=2026-02-30', '/attendance?id=001&date=20261206', '/attendance?id=&date=2026-12-06', '/attendance?id=001&id=002&date=2026-12-06']:
        assert response_for(path)[0] == 400, path
    assert response_for('/other')[0] == 404
    print('Fake presence API self-test passed')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--self-test', action='store_true')
    args = parser.parse_args()
    if args.self_test:
        self_test()
    else:
        ThreadingHTTPServer(('0.0.0.0', 8080), Handler).serve_forever()
