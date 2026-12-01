"""Read-only Prometheus observer for externally managed Strata inference."""
import argparse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import math
import os
from pathlib import Path
import tempfile
import urllib.request

CGROUP = Path('/sys/fs/cgroup/user.slice/user-1000.slice/user@1000.service/app.slice/strata-gyro-m-abliterated.service')
HEALTH = 'http://100.100.2.2:18089/health'


def inference_metrics(data):
    """Export only numeric, bounded fields; never request text or arbitrary labels."""
    totals, live = data['totals'], data['live']
    hardware, engine = data.get('hardware', {}), data['engine']
    cache = data.get('conversation_cache', {})
    values = {}

    def emit(name, value):
        if isinstance(value, (int, float)) and math.isfinite(value) and value >= 0:
            values['strata_' + name] = value

    for field, name, scale in [
        ('requests', 'requests_total', 1), ('reused', 'prompt_tokens_cached_total', 1),
        ('output_tokens', 'tokens_predicted_total', 1), ('prompt_ms', 'prompt_seconds_total', .001),
        ('decode_ms', 'decode_seconds_total', .001),
        ('drafts_offered', 'spec_decode_draft_tokens_total', 1),
        ('drafts_accepted', 'spec_decode_accepted_tokens_total', 1),
        ('since', 'start_time_seconds', 1),
    ]:
        if field in totals:
            emit(name, totals[field] * scale)
    emit('prompt_tokens_total', max(0, totals['prompt_tokens'] - totals['reused']))
    emit('context_capacity_tokens', engine['max_context'])
    emit('requests_processing', live.get('running', int(live['state'] in ('reading', 'generating'))))
    emit('requests_deferred', live.get('queued'))
    emit('generation_tokens_per_second', hardware.get('tok_s'))
    emit('generation_mean_tokens_per_second', hardware.get('tok_s_mean'))
    emit('prompt_tokens_per_second', hardware.get('prefill_tok_s_mean'))
    context = None
    if live.get('prompt_tokens') is not None:
        context = live['prompt_tokens'] + (live.get('generated') or 0)
    if data.get('requests'):
        last = data['requests'][0]
        emit('last_request_context_tokens', last['prompt_tokens'] + last['output_tokens'])
        emit('last_request_decode_tokens_per_second', last.get('decode_tok_s'))
        if context is None:
            context = last['prompt_tokens'] + last['output_tokens']
    emit('request_context_tokens', context)
    for field, name, scale in [
        ('bytes', 'conversation_cache_bytes', 1), ('budget_mib', 'conversation_cache_budget_bytes', 1048576),
        ('parked', 'conversation_cache_parked', 1), ('slots', 'conversation_cache_slots', 1),
        ('parks', 'conversation_cache_parks_total', 1), ('restores', 'conversation_cache_restores_total', 1),
        ('evictions', 'conversation_cache_evictions_total', 1),
        ('disk_quota_gib', 'disk_cache_quota_bytes', 1073741824),
    ]:
        if field in cache:
            emit(name, cache[field] * scale)
    # The durable cache: what it holds and every save, restore, eviction or refusal it counted.
    disk = cache.get('disk') or {}
    for field, name, scale in [
        ('entries', 'disk_cache_entries', 1), ('bytes', 'disk_cache_bytes', 1),
        ('purged', 'disk_cache_purged_entries', 1),
        ('invalid', 'disk_cache_invalid_total', 1), ('tokens', 'disk_cache_last_tokens', 1),
        ('saves', 'disk_cache_saves_total', 1), ('restores', 'disk_cache_restores_total', 1),
        ('skipped', 'disk_cache_skipped_total', 1), ('evictions', 'disk_cache_evictions_total', 1),
        ('written', 'disk_cache_written_bytes_total', 1), ('reused', 'disk_cache_reused_bytes_total', 1),
        ('last_ms', 'disk_cache_last_operation_seconds', .001),
    ]:
        if field in disk:
            emit(name, disk[field] * scale)
    return ''.join(f'{name} {value}\n' for name, value in values.items())


def inference():
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    request = urllib.request.Request(HEALTH.replace('/health', '/metrics'),
                                    headers={'Authorization': 'Bearer ' + os.environ['STRATA_API_KEY']})
    with opener.open(request, timeout=2) as response:
        data = json.load(response)
    return inference_metrics(data)


def healthy():
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        with opener.open(HEALTH, timeout=2) as response:
            data = json.load(response)
        return (data.get('service') == 'strata' and data.get('loaded') is True
                and data.get('model') == 'qwen3.8-flash-next-gyro-m-abliterated')
    except (OSError, ValueError):
        return False


def metrics(path=CGROUP):
    values: dict[str, int | float] = {'strata_service_cgroup_present': int(path.exists())}
    if path.exists():
        cpu = dict(line.split() for line in (path / 'cpu.stat').read_text().splitlines())
        values['strata_service_cpu_usage_seconds_total'] = int(cpu['usage_usec']) / 1000000
        for file, name in [('memory.current', 'memory_current_bytes'), ('memory.peak', 'memory_peak_bytes'),
                           ('memory.swap.current', 'swap_current_bytes')]:
            values['strata_service_' + name] = int((path / file).read_text())
        stats = dict(line.split() for line in (path / 'memory.stat').read_text().splitlines())
        for field in ('anon', 'file', 'shmem'):
            values['strata_service_memory_' + field + '_bytes'] = int(stats[field])
        events = dict(line.split() for line in (path / 'memory.events').read_text().splitlines())
        values['strata_service_oom_kills_total'] = int(events['oom_kill'])
        values['strata_service_memory_limit_hits_total'] = int(events.get('max', 0))
        limit = (path / 'memory.max').read_text().strip()
        if limit != 'max':
            values['strata_service_memory_limit_bytes'] = int(limit)
    return '\n'.join(name + '{service="strata-gyro-m-abliterated.service"} ' + str(value) for name, value in values.items()) + '\n'


class Handler(BaseHTTPRequestHandler):
    def log_message(self, format, *args):
        pass

    def do_GET(self):
        if self.path == '/metrics':
            try:
                up = healthy()
                body = metrics() + f'strata_service_up {int(up)}\n'
                try:
                    if not up:
                        raise ValueError('Expected M backend unavailable')
                    body += inference() + 'strata_inference_metrics_up 1\n'
                except (OSError, ValueError, KeyError, TypeError):
                    # Failed collection omits inference values: absence is not zero usage.
                    body += 'strata_inference_metrics_up 0\n'
                status, content_type = 200, 'text/plain; version=0.0.4'
            except (OSError, ValueError, KeyError):
                body, status, content_type = 'Strata counters unavailable\n', 503, 'text/plain'
        elif self.path == '/health':
            up = healthy()
            body, status, content_type = json.dumps({'strata_loaded': up}), 200 if up else 503, 'application/json'
        else:
            body, status, content_type = 'Not found\n', 404, 'text/plain'
        data = body.encode()
        self.send_response(status)
        self.send_header('Content-Type', content_type)
        self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        self.wfile.write(data)


def self_check():
    with tempfile.TemporaryDirectory() as directory:
        path = Path(directory)
        for name, text in {'cpu.stat': 'usage_usec 1250000\n', 'memory.current': '4096',
                           'memory.peak': '8192', 'memory.swap.current': '0', 'memory.max': '16384',
                           'memory.stat': 'anon 2048\nfile 2048\nshmem 1024\n',
                           'memory.events': 'oom_kill 0\n'}.items():
            (path / name).write_text(text)
        text = metrics(path)
        assert 'cpu_usage_seconds_total{service="strata-gyro-m-abliterated.service"} 1.25' in text
        assert 'memory_current_bytes{service="strata-gyro-m-abliterated.service"} 4096' in text
        assert 'cgroup_present{service="strata-gyro-m-abliterated.service"} 0' in metrics(path / 'missing')
    from unittest.mock import patch
    with patch('urllib.request.build_opener') as opener:
        response = opener.return_value.open.return_value.__enter__.return_value
        for model, loaded, expected in [('qwen3.8-flash-next-gyro-m-abliterated', True, True),
                                        ('qwen3.8-flash-next-iq3_xxs', True, False),
                                        ('qwen3.8-flash-next-gyro-m-abliterated', False, False)]:
            response.read.return_value = json.dumps({'service': 'strata', 'model': model, 'loaded': loaded}).encode()
            assert healthy() is expected
    sample = {'totals': {'prompt_tokens': 100, 'reused': 70, 'requests': 2,
                        'output_tokens': 8, 'prompt_ms': 2000, 'decode_ms': 4000,
                        'drafts_offered': 10, 'drafts_accepted': 6},
              'live': {'state': 'idle', 'queued': 0}, 'engine': {'max_context': 262144},
              'hardware': {'tok_s': 0, 'tok_s_mean': float('nan')},
              'requests': [{'prompt_tokens': 50, 'output_tokens': 8, 'projection': 'PRIVATE TEXT'}],
              'conversation_cache': {'bytes': 1024, 'budget_mib': 5, 'disk_quota_gib': 2,
                                    'disk': {'entries': 7, 'bytes': 2048, 'saves': 3, 'skipped': 1,
                                             'evictions': 2, 'last_ms': 250, 'last_event': 'skipped'}}}
    text = inference_metrics(sample)
    assert 'strata_prompt_tokens_total 30\n' in text
    assert 'strata_prompt_seconds_total 2.0\n' in text
    assert 'strata_requests_processing 0\n' in text
    assert 'strata_last_request_context_tokens 58\n' in text
    assert 'strata_request_context_tokens 58\n' in text
    assert 'strata_conversation_cache_budget_bytes 5242880\n' in text
    assert 'strata_disk_cache_entries 7\n' in text
    assert 'strata_disk_cache_quota_bytes 2147483648\n' in text
    assert 'strata_disk_cache_saves_total 3\n' in text
    assert 'strata_disk_cache_skipped_total 1\n' in text
    assert 'strata_disk_cache_last_operation_seconds 0.25\n' in text
    assert 'last_event' not in text and 'skipped\n' not in text   # only numbers leave the observer
    assert 'PRIVATE TEXT' not in text and 'nan' not in text
    sample['live'].update(state='generating', running=2)
    assert 'strata_requests_processing 2\n' in inference_metrics(sample)
    sample['live'].update(prompt_tokens=80, generated=12)
    assert 'strata_request_context_tokens 92\n' in inference_metrics(sample)
    print('Observer counter and absent-service checks passed')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--self-check', action='store_true')
    args = parser.parse_args()
    if args.self_check:
        self_check()
    else:
        address = (os.environ['NOMAD_IP_metrics'], int(os.environ['NOMAD_PORT_metrics']))
        ThreadingHTTPServer(address, Handler).serve_forever()
