"""只在本机运行量化中文 BGE，返回素材序号或段落相似度，不保存文本或向量。"""
import hashlib
import json
import pathlib
import re
import sys
import unicodedata

import numpy as np
import onnxruntime as ort


def verified(name, digest):
    data = (pathlib.Path(sys.argv[1]) / name).read_bytes()
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError("模型校验失败")
    return data


vocab = verified("vocab.txt", "45bbac6b341c319adc98a532532882e91a9cefc0329aa57bac9ae761c27b291c")
ids = {word: i for i, word in enumerate(vocab.decode().splitlines())}


def encode(text):
    # 中文按字切分，连续拉丁字母和数字按词表做最长匹配。
    pieces = []
    for word in re.findall(r"[a-z0-9]+|[^\s]", unicodedata.normalize("NFKC", text).lower()):
        parts = []
        start = 0
        while start < len(word):
            for end in range(min(start+100, len(word)), start, -1):
                token = ("##" if start else "") + word[start:end]
                if token in ids:
                    parts.append(ids[token])
                    start = end
                    break
            else:
                parts = [ids["[UNK]"]]
                break
        pieces.extend(parts)
        if len(pieces) >= 254:
            break
    return [ids["[CLS]"]] + pieces[:254] + [ids["[SEP]"]]


request = json.load(sys.stdin)
if request["v"] != 1 or not 1 <= len(request["notes"]) <= 256:
    raise ValueError("无效查询")
model = verified("model.onnx", "15b717c382bcb518ba457b93ea6850ede7f4f1cd8937454aa06972366cd19bcc")
opts = ort.SessionOptions()
opts.intra_op_num_threads = 2
session = ort.InferenceSession(model, opts, providers=["CPUExecutionProvider"])
split = request.get("split", 0)
texts = request["notes"] if split else [request["query"], *request["notes"]]
vectors = []
for start in range(0, len(texts), 12):
    rows = [encode(s) for s in texts[start:start+12]]
    batch = np.zeros((len(rows), max(map(len, rows))), dtype=np.int64)
    for i, row in enumerate(rows):
        batch[i, :len(row)] = row
    outputs = session.run(None, {"input_ids": batch, "attention_mask": (batch != 0).astype(np.int64),
                                 "token_type_ids": np.zeros_like(batch)})[0]
    outputs = (outputs * (batch != 0)[:, :, None]).sum(axis=1)
    vectors.append(outputs / np.linalg.norm(outputs, axis=1, keepdims=True))
matrix = np.concatenate(vectors)
if split:
    scores = matrix[:split] @ matrix[split:].T
    print(json.dumps({"jobId": request["jobId"], "scores": scores.clip(-1, 1).astype(float).round(4).tolist()}, allow_nan=False))
else:
    scores = matrix[1:] @ matrix[0]
    print(json.dumps({"jobId": request["jobId"], "order": np.argsort(-scores)[:20].tolist()}))
