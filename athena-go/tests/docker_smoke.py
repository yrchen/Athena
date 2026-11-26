#!/usr/bin/env python3
"""Isolated Docker smoke: synthetic data and ephemeral Compose resources."""
import argparse
import contextlib
import os
import pathlib
import re
import socket
import subprocess
import tempfile
import time
import urllib.request
import uuid

from smoke_terminal import Terminal

if not __debug__:
    raise RuntimeError("Run this smoke test without Python optimization; assertions are required.")

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--platform", choices=["linux/arm64","linux/amd64"],help="Build and run selected architecture")
parser.add_argument("--baseline-image", help="Existing local image used to populate a volume before upgrading to this checkout")
args = parser.parse_args()

workdir = pathlib.Path(__file__).resolve().parents[1]
project = 'athena-m1-smoke-' + uuid.uuid4().hex[:12]
image = 'athena-go:' + project
workspace = tempfile.TemporaryDirectory(prefix=project)
override = pathlib.Path(workspace.name) / 'compose.yaml'
def use_image(name):
    # Image names may come from the caller; quote them as a JSON string (valid YAML).
    import json
    override.write_text('services:\n  athena:\n    image: ' + json.dumps(name) + '\n' + ('    platform: ' + args.platform + '\n' if args.platform else ''))

use_image(image)
env = dict(os.environ, ATHENA_DEMO='1', ATHENA_TELNET_PORT='0', ATHENA_SSH_PORT='0', ATHENA_WEB_PORT='0')
compose = ['docker', 'compose', '-p', project, '-f', str(workdir/'compose.yaml'), '-f', str(override)]

def docker(*args, **kwargs):
    return subprocess.check_output(compose + list(args), env=env, cwd=workdir, text=True, **kwargs).strip()

def port(number):
    bind = docker('port', 'athena', str(number))
    assert bind.startswith('127.0.0.1:'), bind
    return int(bind.rsplit(':', 1)[1])

def visit(number, path):
    with urllib.request.urlopen(f'http://127.0.0.1:{number}{path}', timeout=3) as response:
        assert response.status == 200
        return response.read().decode('utf-8')

def ready(expected='站務公告'):
    end = time.monotonic() + 15
    while time.monotonic() < end:
        try:
            number = port(8080)
            body = visit(number, '/')
        except (OSError, subprocess.CalledProcessError):
            time.sleep(.15)
            continue
        assert expected in body, body
        return number
    raise RuntimeError('Web listener did not become ready')


def healthy():
    container = docker('ps','-q','athena')
    end = time.monotonic() + 30
    while time.monotonic() < end:
        status = subprocess.check_output(['docker','inspect','--format','{{.State.Health.Status}}',container],text=True).strip()
        if status == 'healthy':
            print('Docker health status: healthy',flush=True)
            return
        time.sleep(.25)
    raise RuntimeError('Docker healthcheck did not become healthy')


def key():
    return docker('exec', '-T', 'athena', 'cat', '/data/ssh_host_ed25519_key.pub').split()[:2]

def login(known_hosts, public_key, user="operator", method="password"):
    ssh_port = port(2222)
    known_hosts.write_text(f'[127.0.0.1]:{ssh_port} '+' '.join(public_key)+'\n')
    return Terminal(['/usr/bin/ssh', '-F', '/dev/null', '-tt', '-o', 'LogLevel=ERROR', '-o', f'UserKnownHostsFile={known_hosts}',
                     '-o', 'StrictHostKeyChecking=yes', '-o', f'PreferredAuthentications={method}', '-p', str(ssh_port), f'{user}@127.0.0.1'], workdir, env)

def telnet_verify(encoding):
    with socket.create_connection(('127.0.0.1', port(2323)), timeout=5) as conn:
        pending = b''
        def until(text):
            nonlocal pending
            mark = text.encode(encoding)
            while mark not in pending:
                packet = conn.recv(4096)
                assert packet
                pending += packet
            first, pending = pending.split(mark, 1)
            return first+mark
        until('1) Big5  2) UTF-8 [1] ')
        conn.sendall(b'\xff\xfd\x00\xff\xfd\x01\xff\xfd\x03\xff\xfb\x03' + (b'\r\n' if encoding=='big5' else b'2\r\n'))
        until('請輸入訪客帳號 guest：')
        conn.sendall(b'guest\r\n')
        assert '站務公告'.encode(encoding) in until('Q 離站')
        conn.sendall(b'\r\n')
        assert '雅典娜的第一篇公告'.encode(encoding) in until('Q 離站')
        conn.sendall(b'\r\n')
        assert '\x1b[1;33m歡迎來到雅典娜！\x1b[0m'.encode(encoding) in until('Q 離站')
        conn.sendall(b'q')
        until('下次見！')

try:
    env['ATHENA_DEMO'] = '0'
    docker('up', '-d', '--build')
    architecture = subprocess.check_output(['docker','image','inspect','--format','{{.Architecture}}',image], text=True).strip()
    print(f'Image architecture: {architecture}', flush=True)
    if args.platform:
        assert architecture == args.platform.split('/')[1], architecture
    empty = ready('目前沒有項目')
    assert visit(empty, '/healthz') == 'ok\n'
    healthy()
    docker('exec','-T','athena','athena','-db','/data/athena.sqlite','health','http://127.0.0.1:8080/healthz')
    assert '站務公告' not in visit(empty, '/')
    docker('down', '--volumes')
    env['ATHENA_DEMO'] = '1'
    print('Default without demo: clean empty catalog PASS', flush=True)
    if args.baseline_image:
        subprocess.check_call(['docker', 'image', 'inspect', '--format', '{{.Id}}', args.baseline_image], stdout=subprocess.DEVNULL)
        use_image(args.baseline_image)
        print(f'Populate volume using baseline image {args.baseline_image}', flush=True)
    docker('up', '-d', '--no-build', '--pull', 'never')
    web = ready()
    uid = docker('exec','-T','athena','id','-u')
    assert uid == '10001', uid
    telnet_verify('big5')
    telnet_verify('utf-8')
    pub = key()
    password = 'synthetic docker administrator password'
    with Terminal(compose+['run','--rm','athena','bootstrap','operator'], workdir, env) as term:
        term.wait('站務密碼: ')
        term.send(password)
        assert term.finish() == 0

    with tempfile.TemporaryDirectory() as directory:
        known = pathlib.Path(directory)/'known_hosts'
        with login(known, pub) as term:
            term.wait('password: ')
            term.send(password)
            term.wait('> ')
            term.send('post 1')
            term.wait('主旨: ')
            term.send('Docker 持久化')
            term.wait('句點。')
            term.send('合成資料')
            term.send('.')
            term.wait('已發表')
            term.wait('> ')
            term.send('invite')
            term.wait('邀請碼 ')
            invitation = term.wait('\r\n').strip()
            assert re.fullmatch(r'[0-9a-f]{64}', invitation)
            term.wait('> ')
        member_password = 'synthetic docker member password'
        with login(known, pub, 'register', 'keyboard-interactive') as term:
            term.wait('帳號: ')
            term.send('reader')
            term.wait('邀請碼或重設碼: ')
            term.send(invitation)
            term.wait('新密碼: ')
            term.send(member_password)
            term.wait('> ')
        with login(known, pub) as term:
            term.wait('password: ')
            term.send(password)
            term.wait('> ')
            term.send('send reader')
            term.wait('主旨: ')
            term.send('Docker 站內信')
            term.wait('句點。')
            term.send('合成站內信內容')
            term.send('.')
            term.wait('已寄出站內信')
            term.wait('> ')
        with login(known, pub, 'reader') as term:
            term.wait('password: ')
            term.send(member_password)
            term.wait('> ')
            term.send('inbox')
            term.wait('Docker 站內信')
            term.wait('> ')
            term.send('mail 1')
            term.wait('合成站內信內容')
            term.wait('> ')
        assert 'Docker 持久化' in visit(web, '/boards/1')
        docker('run','--rm','-T','athena','backup','/data/rehearsal.sqlite')
        docker('run','--rm','-T','athena','-db','/data/rehearsal.sqlite','check')
        print('Docker Compose: uid 10001, Big5/UTF-8 Telnet, Web, SSH, bootstrap, invitation, private mail, backup/check PASS', flush=True)

        docker('down')
        env['ATHENA_DEMO']='0'
        if args.baseline_image:
            use_image(image)
            print('Upgrade the unchanged baseline volume to the new image', flush=True)
        docker('up','-d','--no-build','--pull','never')
        web = ready()
        assert key() == pub
        telnet_verify('big5')
        telnet_verify('utf-8')
        assert 'Docker 持久化' in visit(web, '/boards/1')
        assert docker('exec','-T','athena','id','-u') == '10001'
        with login(known, pub) as term:
            term.wait('password: ')
            term.send(password)
            term.wait('> ')
            term.send('boards')
            term.wait('站務公告')
            term.wait('> ')
            term.send('post 1')
            term.wait('主旨: ')
            term.send('Docker 升級後發文')
            term.wait('句點。')
            term.send('合成資料')
            term.send('.')
            term.wait('已發表')
            term.wait('> ')
        assert 'Docker 升級後發文' in visit(web, '/boards/1')
        with login(known, pub, 'reader') as term:
            term.wait('password: ')
            term.send(member_password)
            term.wait('> ')
            term.send('mail 1')
            term.wait('合成站內信內容')
            term.wait('> ')
        docker('run','--rm','-T','athena','check')
        docker('run','--rm','-T','athena','-db','/data/rehearsal.sqlite','check')
        print('Container recreation: SQLite articles/accounts/mail, SSH identity and backup persisted PASS', flush=True)
        if args.baseline_image:
            print('Baseline image to new image: unchanged volume and SSH host key PASS', flush=True)
        assert visit(web, '/healthz') == 'ok\n'
        healthy()
        container = docker('ps','-q','athena')
        with socket.create_connection(('127.0.0.1', port(2323)), timeout=5) as idle:
            idle.recv(4096)
            docker('stop','-t','15','athena')
            assert subprocess.check_output(['docker','inspect','--format','{{.State.ExitCode}}',container],text=True).strip() == '0'
        print('Health endpoint and SIGTERM shutdown PASS', flush=True)
        # Restore a separate database file; preserve the synthetic original.
        restore_started = time.monotonic()
        docker('run','--rm','-T','--entrypoint','/bin/sh','athena','-c','cp /data/rehearsal.sqlite /data/restored.sqlite')
        docker('run','--rm','-T','athena','-db','/data/restored.sqlite','check')
        previous = override.read_text()
        override.write_text(previous + '    command: [serve, -db, /data/restored.sqlite]\n')
        docker('up','-d','--no-build','--pull','never')
        web = ready()
        assert 'Docker 持久化' in visit(web, '/boards/1')
        assert 'Docker 升級後發文' not in visit(web, '/boards/1')
        assert key() == pub
        with login(known, pub, 'reader') as term:
            term.wait('password: ')
            term.send(member_password)
            term.wait('> ')
            term.send('mail 1')
            term.wait('合成站內信內容')
            term.wait('> ')
        print(f'Restore backup to separate database PASS ({time.monotonic()-restore_started:.2f}s)',flush=True)
except BaseException:
    with contextlib.suppress(Exception):
        print(docker('logs','--no-color'))
    raise
finally:
    docker('down','--volumes')
    workspace.cleanup()
