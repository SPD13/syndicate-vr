#!/usr/bin/env python3
"""A stand-in for GitHub's releases, to test the launcher's updates.

    tools/release/fake_github.py --dist build/dist --port 8765 --tag v0.2.0
    syndicate-vr-launcher --update-url http://127.0.0.1:8765 ...

Serves /repos/SPD13/syndicate-vr/releases/latest as GitHub does (the tag,
notes, the files of --dist as assets) and the files under /dl/.
"""
import argparse
import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--dist', required=True)
    ap.add_argument('--port', type=int, default=8765)
    ap.add_argument('--tag', required=True)
    ap.add_argument('--repo', default='SPD13/syndicate-vr')
    a = ap.parse_args()
    dist = os.path.abspath(a.dist)

    class H(BaseHTTPRequestHandler):
        def do_GET(self):
            base = f'http://127.0.0.1:{a.port}'
            if self.path == f'/repos/{a.repo}/releases/latest':
                assets = [{'name': n, 'browser_download_url': f'{base}/dl/{n}',
                           'size': os.path.getsize(os.path.join(dist, n))}
                          for n in sorted(os.listdir(dist)) if not n.endswith('.sha256')]
                body = json.dumps({'tag_name': a.tag, 'name': a.tag, 'body': '## Test release\n\n- updates',
                                   'html_url': f'{base}/release', 'assets': assets}).encode()
                self.send_response(200)
                self.send_header('Content-Type', 'application/json')
                self.send_header('Content-Length', str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            if self.path.startswith('/dl/'):
                p = os.path.join(dist, os.path.basename(self.path))
                if os.path.isfile(p):
                    self.send_response(200)
                    self.send_header('Content-Length', str(os.path.getsize(p)))
                    self.end_headers()
                    with open(p, 'rb') as f:
                        while True:
                            b = f.read(1 << 20)
                            if not b:
                                break
                            self.wfile.write(b)
                    return
            self.send_error(404)

        def log_message(self, fmt, *args):
            print('fake_github:', fmt % args, flush=True)

    print(f'fake GitHub on http://127.0.0.1:{a.port} serving {dist} as {a.tag}', flush=True)
    ThreadingHTTPServer(('127.0.0.1', a.port), H).serve_forever()


if __name__ == '__main__':
    main()
