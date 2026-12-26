"""Optional engineering reference. Only the bundled public NASA test image is used."""
from pathlib import Path
import base64
import json
import cv2
import numpy as np
from skimage import data

native = Path(__file__).resolve().parents[1] / "native"
img = cv2.cvtColor(data.astronaut(), cv2.COLOR_RGB2BGR)
small = cv2.resize(img, (320, 320))
detector = cv2.FaceDetectorYN.create(str(native / "face_detection_yunet_2026may.onnx"), "", (512, 512), 0.8, 0.3)
recognizer = cv2.FaceRecognizerSF.create(str(native / "face_recognition_sface_2021dec.onnx"), "")
samples = []
for name, frame in [
    ("portrait", img),
    ("dim", cv2.convertScaleAbs(img, alpha=0.65)),
    ("group", np.concatenate([small, cv2.flip(small, 1)], axis=1)),
]:
    detector.setInputSize((frame.shape[1], frame.shape[0]))
    faces = []
    for detection in detector.detect(frame)[1]:
        features = recognizer.feature(recognizer.alignCrop(frame, detection)).flatten()
        faces.append(dict(Detection=detection.tolist(), Vector=(features / np.linalg.norm(features)).tolist()))
    samples.append(dict(Name=name, PNG=base64.b64encode(cv2.imencode(".png", frame)[1]).decode(), Faces=faces))
print(json.dumps(samples))
