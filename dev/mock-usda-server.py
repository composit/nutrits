#!/usr/bin/env python3
"""
Mock USDA Food Data Central API for local development.
Can either return mock data or proxy to the real USDA API if API key is provided.
"""

import json
import os
from flask import Flask, request, jsonify
import requests

app = Flask(__name__)
PORT = int(os.environ.get('PORT', 8082))
REAL_USDA_API_KEY = os.environ.get('REAL_USDA_API_KEY', '')
REAL_USDA_BASE_URL = 'https://api.nal.usda.gov/fdc/v1'

# Mock food database
MOCK_FOODS = {
    "chicken": {
        "fdcId": 171477,
        "description": "Chicken, broilers or fryers, breast, meat only, cooked, roasted",
        "dataType": "Survey (FNDDS)",
        "foodNutrients": [
            {"nutrientId": 1008, "nutrientName": "Energy", "value": 165, "unitName": "kcal"},
            {"nutrientId": 1003, "nutrientName": "Protein", "value": 31.0, "unitName": "g"},
            {"nutrientId": 1004, "nutrientName": "Total lipid (fat)", "value": 3.6, "unitName": "g"},
            {"nutrientId": 1005, "nutrientName": "Carbohydrate, by difference", "value": 0, "unitName": "g"},
            {"nutrientId": 1079, "nutrientName": "Fiber, total dietary", "value": 0, "unitName": "g"},
            {"nutrientId": 2000, "nutrientName": "Sugars, total", "value": 0, "unitName": "g"},
        ]
    },
    "rice": {
        "fdcId": 168878,
        "description": "Rice, white, long-grain, regular, enriched, cooked",
        "dataType": "Survey (FNDDS)",
        "foodNutrients": [
            {"nutrientId": 1008, "nutrientName": "Energy", "value": 130, "unitName": "kcal"},
            {"nutrientId": 1003, "nutrientName": "Protein", "value": 2.7, "unitName": "g"},
            {"nutrientId": 1004, "nutrientName": "Total lipid (fat)", "value": 0.3, "unitName": "g"},
            {"nutrientId": 1005, "nutrientName": "Carbohydrate, by difference", "value": 28.2, "unitName": "g"},
            {"nutrientId": 1079, "nutrientName": "Fiber, total dietary", "value": 0.4, "unitName": "g"},
            {"nutrientId": 2000, "nutrientName": "Sugars, total", "value": 0.1, "unitName": "g"},
        ]
    },
    "broccoli": {
        "fdcId": 170379,
        "description": "Broccoli, cooked, boiled, drained, without salt",
        "dataType": "Survey (FNDDS)",
        "foodNutrients": [
            {"nutrientId": 1008, "nutrientName": "Energy", "value": 35, "unitName": "kcal"},
            {"nutrientId": 1003, "nutrientName": "Protein", "value": 2.4, "unitName": "g"},
            {"nutrientId": 1004, "nutrientName": "Total lipid (fat)", "value": 0.4, "unitName": "g"},
            {"nutrientId": 1005, "nutrientName": "Carbohydrate, by difference", "value": 7.2, "unitName": "g"},
            {"nutrientId": 1079, "nutrientName": "Fiber, total dietary", "value": 3.3, "unitName": "g"},
            {"nutrientId": 2000, "nutrientName": "Sugars, total", "value": 1.4, "unitName": "g"},
            {"nutrientId": 1106, "nutrientName": "Vitamin A, IU", "value": 1548, "unitName": "IU"},
            {"nutrientId": 1162, "nutrientName": "Vitamin C, total ascorbic acid", "value": 64.9, "unitName": "mg"},
        ]
    },
    "apple": {
        "fdcId": 171688,
        "description": "Apples, raw, with skin",
        "dataType": "Survey (FNDDS)",
        "foodNutrients": [
            {"nutrientId": 1008, "nutrientName": "Energy", "value": 52, "unitName": "kcal"},
            {"nutrientId": 1003, "nutrientName": "Protein", "value": 0.3, "unitName": "g"},
            {"nutrientId": 1004, "nutrientName": "Total lipid (fat)", "value": 0.2, "unitName": "g"},
            {"nutrientId": 1005, "nutrientName": "Carbohydrate, by difference", "value": 13.8, "unitName": "g"},
            {"nutrientId": 1079, "nutrientName": "Fiber, total dietary", "value": 2.4, "unitName": "g"},
            {"nutrientId": 2000, "nutrientName": "Sugars, total", "value": 10.4, "unitName": "g"},
        ]
    },
    "salmon": {
        "fdcId": 175167,
        "description": "Fish, salmon, Atlantic, farmed, cooked, dry heat",
        "dataType": "Survey (FNDDS)",
        "foodNutrients": [
            {"nutrientId": 1008, "nutrientName": "Energy", "value": 206, "unitName": "kcal"},
            {"nutrientId": 1003, "nutrientName": "Protein", "value": 22.1, "unitName": "g"},
            {"nutrientId": 1004, "nutrientName": "Total lipid (fat)", "value": 12.4, "unitName": "g"},
            {"nutrientId": 1005, "nutrientName": "Carbohydrate, by difference", "value": 0, "unitName": "g"},
            {"nutrientId": 1258, "nutrientName": "Fatty acids, total saturated", "value": 2.5, "unitName": "g"},
        ]
    }
}


def find_mock_food(query):
    """Find a mock food by searching the query string."""
    query_lower = query.lower()
    for key, food_data in MOCK_FOODS.items():
        if key in query_lower:
            return food_data
    # Default fallback
    return {
        "fdcId": 999999,
        "description": f"Mock food result for: {query}",
        "dataType": "Survey (FNDDS)",
        "foodNutrients": [
            {"nutrientId": 1008, "nutrientName": "Energy", "value": 150, "unitName": "kcal"},
            {"nutrientId": 1003, "nutrientName": "Protein", "value": 10.0, "unitName": "g"},
        ]
    }


@app.route('/health', methods=['GET'])
def health():
    """Health check endpoint."""
    mode = "proxy" if REAL_USDA_API_KEY else "mock"
    return jsonify({"status": "healthy", "service": "mock-usda", "mode": mode}), 200


@app.route('/fdc/v1/foods/search', methods=['GET', 'POST'])
def search_foods():
    """
    Mock USDA food search endpoint.
    If REAL_USDA_API_KEY is set, proxies to real API. Otherwise returns mock data.
    """
    if request.method == 'GET':
        query = request.args.get('query', '')
        page_size = request.args.get('pageSize', 10)
    else:
        data = request.get_json() or {}
        query = data.get('query', '')
        page_size = data.get('pageSize', 10)

    # If real API key is provided, proxy to real USDA API
    if REAL_USDA_API_KEY:
        try:
            params = {'query': query, 'pageSize': page_size, 'api_key': REAL_USDA_API_KEY}
            response = requests.get(f'{REAL_USDA_BASE_URL}/foods/search', params=params, timeout=10)
            return jsonify(response.json()), response.status_code
        except Exception as e:
            return jsonify({"error": f"Failed to proxy to real USDA API: {str(e)}"}), 500

    # Otherwise return mock data
    mock_food = find_mock_food(query)

    return jsonify({
        "totalHits": 1,
        "currentPage": 1,
        "totalPages": 1,
        "foods": [
            {
                "fdcId": mock_food["fdcId"],
                "description": mock_food["description"],
                "dataType": mock_food["dataType"],
                "score": 100.0
            }
        ]
    }), 200


@app.route('/fdc/v1/food/<int:fdc_id>', methods=['GET'])
def get_food_details(fdc_id):
    """
    Mock USDA food details endpoint.
    If REAL_USDA_API_KEY is set, proxies to real API. Otherwise returns mock data.
    """
    # If real API key is provided, proxy to real USDA API
    if REAL_USDA_API_KEY:
        try:
            params = {'api_key': REAL_USDA_API_KEY}
            response = requests.get(f'{REAL_USDA_BASE_URL}/food/{fdc_id}', params=params, timeout=10)
            return jsonify(response.json()), response.status_code
        except Exception as e:
            return jsonify({"error": f"Failed to proxy to real USDA API: {str(e)}"}), 500

    # Otherwise return mock data
    # Try to find matching food by FDC ID
    for food_data in MOCK_FOODS.values():
        if food_data["fdcId"] == fdc_id:
            return jsonify(food_data), 200

    # Default fallback
    return jsonify({
        "fdcId": fdc_id,
        "description": f"Mock food with ID {fdc_id}",
        "dataType": "Survey (FNDDS)",
        "foodNutrients": [
            {"nutrientId": 1008, "nutrientName": "Energy", "value": 150, "unitName": "kcal"},
            {"nutrientId": 1003, "nutrientName": "Protein", "value": 10.0, "unitName": "g"},
        ]
    }), 200


if __name__ == '__main__':
    print(f"Starting mock USDA service on port {PORT}")
    if REAL_USDA_API_KEY:
        print("Running in PROXY mode - will forward requests to real USDA API")
    else:
        print("Running in MOCK mode - will return canned responses")
        print("Set REAL_USDA_API_KEY environment variable to proxy to real API")
    app.run(host='0.0.0.0', port=PORT, debug=True)
