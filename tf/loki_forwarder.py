import base64
import gzip
import json
import os
import urllib.request
from datetime import datetime

LOKI_URL = os.environ['LOKI_URL']
LOKI_USERNAME = os.environ['LOKI_USERNAME']
LOKI_API_KEY = os.environ['LOKI_API_KEY']

def handler(event, context):
    """Forward CloudWatch Logs to Grafana Loki"""

    # Decode and decompress CloudWatch Logs data
    compressed_payload = base64.b64decode(event['awslogs']['data'])
    uncompressed_payload = gzip.decompress(compressed_payload)
    log_data = json.loads(uncompressed_payload)

    # Extract log events
    log_group = log_data['logGroup']
    log_stream = log_data['logStream']
    log_events = log_data['logEvents']

    # Build Loki streams
    streams = []
    for log_event in log_events:
        timestamp_ns = str(log_event['timestamp'] * 1000000)  # Convert ms to ns
        message = log_event['message']

        stream = {
            "stream": {
                "log_group": log_group,
                "log_stream": log_stream,
                "job": "cloudwatch"
            },
            "values": [
                [timestamp_ns, message]
            ]
        }
        streams.append(stream)

    # Send to Loki
    loki_payload = {
        "streams": streams
    }

    # Create auth header
    auth_string = f"{LOKI_USERNAME}:{LOKI_API_KEY}"
    auth_bytes = auth_string.encode('utf-8')
    auth_b64 = base64.b64encode(auth_bytes).decode('utf-8')

    headers = {
        'Content-Type': 'application/json',
        'Authorization': f'Basic {auth_b64}'
    }

    req = urllib.request.Request(
        LOKI_URL,
        data=json.dumps(loki_payload).encode('utf-8'),
        headers=headers,
        method='POST'
    )

    try:
        with urllib.request.urlopen(req) as response:
            print(f"Successfully forwarded {len(log_events)} log events to Loki")
            return {
                'statusCode': 200,
                'body': json.dumps('Success')
            }
    except Exception as e:
        print(f"Error forwarding to Loki: {str(e)}")
        raise
