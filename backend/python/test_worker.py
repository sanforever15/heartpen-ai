import json
from pathlib import Path
import subprocess
import sys
import unittest


class ProtocolTest(unittest.TestCase):
    def run_job(self, **changes):
        job = dict(v=1, jobId='j7', sourceRevision='r18', task='segment',
                   blocks=[dict(id='p93', text='雾散了。船靠了岸。')])
        job.update(changes)
        return subprocess.run(
            [sys.executable, '-I', '-S', Path(__file__).with_name('worker.py')],
            input=json.dumps(job, ensure_ascii=False).encode() + b'\n',
            capture_output=True, timeout=5)

    def test_chinese(self):
        result = self.run_job()
        self.assertEqual(result.returncode, 0)
        self.assertEqual(json.loads(result.stdout), dict(
            v=1, jobId='j7', sourceRevision='r18', status='completed',
            results=[dict(blockId='p93', sentences=['雾散了。', '船靠了岸。'])]))

    def test_reject_unknown_or_invalid_input_without_leaking_text(self):
        for change in [dict(task='other'), dict(v=True), dict(jobId=''),
                       dict(path='file'), dict(blocks=[]),
                       dict(blocks=[dict(id='a', text='雾' * 100000)])]:
            result = self.run_job(**change)
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual(result.stdout + result.stderr, b'')


if __name__ == '__main__':
    unittest.main()
