#!/usr/bin/env python3
"""
Local mock server for self-testing all balance API providers in agent-quota:
  - DeepSeek
  - OpenRouter
  - Moonshot (Kimi)
  - SiliconFlow
  - One-API / New-API

Usage:
  python scripts/mock_providers.py
"""

import json
from http.server import BaseHTTPRequestHandler, HTTPServer

PORT = 18080

RESPONSES = {
    "/deepseek/user/balance": {
        "is_available": True,
        "balance_infos": [
            {
                "currency": "CNY",
                "total_balance": "18.50",
                "granted_balance": "5.00",
                "topped_up_balance": "13.50",
            }
        ],
    },
    "/openrouter/api/v1/credits": {
        "data": {
            "total_credits": 25.00,
            "total_usage": 6.75,
        }
    },
    "/moonshot/v1/users/me/balance": {
        "status": True,
        "data": {
            "available_balance": 42.80,
            "voucher_balance": 10.00,
            "cash_balance": 32.80,
        },
    },
    "/siliconflow/v1/user/info": {
        "data": {
            "totalBalance": "19.90",
            "balance": "14.00",
        }
    },
    "/oneapi/v1/dashboard/billing/subscription": {
        "hard_limit_usd": 50.00,
    },
    "/oneapi/v1/dashboard/billing/usage": {
        "total_usage": 1250.0,  # $12.50 in cents
    },
}


class MockHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        payload = RESPONSES.get(self.path)
        if payload is None:
            self.send_response(404)
            self.end_headers()
            self.wfile.write(b'{"error":"not found"}')
            return
        body = json.dumps(payload).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


if __name__ == "__main__":
    print(f"Mock Balance Providers listening on http://127.0.0.1:{PORT}")
    print("\nPaste into %APPDATA%\\agent-quota\\config.json to self-test all 5 providers:\n")
    snippet = {
        "enable_deepseek": True,
        "deepseek_api_key": "mock",
        "deepseek_endpoint": f"http://127.0.0.1:{PORT}/deepseek/user/balance",
        "enable_openrouter": True,
        "openrouter_api_key": "mock",
        "openrouter_endpoint": f"http://127.0.0.1:{PORT}/openrouter/api/v1/credits",
        "enable_moonshot": True,
        "moonshot_api_key": "mock",
        "moonshot_endpoint": f"http://127.0.0.1:{PORT}/moonshot/v1/users/me/balance",
        "enable_siliconflow": True,
        "siliconflow_api_key": "mock",
        "siliconflow_endpoint": f"http://127.0.0.1:{PORT}/siliconflow/v1/user/info",
        "enable_oneapi": True,
        "oneapi_base_url": f"http://127.0.0.1:{PORT}/oneapi",
        "oneapi_api_key": "mock",
        "oneapi_currency": "USD",
    }
    print(json.dumps(snippet, indent=2))
    print("\nPress Ctrl+C to stop.")
    HTTPServer(("127.0.0.1", PORT), MockHandler).serve_forever()
