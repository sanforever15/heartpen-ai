"""标准库单次分句。仅通过 UTF-8 JSON Lines 交换本批文本。"""
import json
import re
import sys


def valid_id(value):
    return isinstance(value, str) and re.fullmatch(r'[-\w]{1,128}', value)


def segment(job):
    if (set(job) != {'v', 'jobId', 'task', 'sourceRevision', 'blocks'}
            or type(job['v']) is not int or job['v'] != 1 or job['task'] != 'segment'
            or not valid_id(job['jobId']) or not valid_id(job['sourceRevision'])
            or not isinstance(job['blocks'], list) or not 1 <= len(job['blocks']) <= 64):
        raise ValueError
    results = []
    seen = set()
    for block in job['blocks']:
        if (set(block) != {'id', 'text'} or not valid_id(block['id'])
                or block['id'] in seen or not isinstance(block['text'], str)
                or not 1 <= len(block['text']) <= 8192):
            raise ValueError
        seen.add(block['id'])
        sentences = re.findall(r'[^。！？!?…]*[。！？!?…]+[”’」』]*|[^。！？!?…]+', block['text'])
        results.append(dict(blockId=block['id'], sentences=sentences))
    return dict(v=1, jobId=job['jobId'], sourceRevision=job['sourceRevision'],
                status='completed', results=results)


if __name__ == '__main__':
    try:
        line = sys.stdin.buffer.readline(262145)
        if len(line) > 262144 or not line.endswith(b'\n'):
            raise ValueError
        reply = segment(json.loads(line.decode('utf-8')))
        sys.stdout.buffer.write(json.dumps(reply, ensure_ascii=False).encode() + b'\n')
    except (TypeError, ValueError, KeyError, RecursionError):
        sys.exit(1)
