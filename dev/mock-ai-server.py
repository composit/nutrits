#!/usr/bin/env python3
"""
Mock Bedrock AI service for local development.
Can use real USDA data if USDA_MOCK_URL is set.
"""

import json
import os
from flask import Flask, request, jsonify
import re
import requests

app = Flask(__name__)
PORT = int(os.environ.get('PORT', 8081))
USDA_MOCK_URL = os.environ.get('USDA_MOCK_URL', '')


def extract_meal_description(prompt):
    """Extract meal description from the prompt."""
    match = re.search(r'following meal: "([^"]+)"', prompt)
    if match:
        return match.group(1)
    return "unknown meal"


def search_usda_food(query):
    """Search for a food in the USDA database."""
    if not USDA_MOCK_URL:
        return None

    try:
        response = requests.get(
            f"{USDA_MOCK_URL}/fdc/v1/foods/search",
            params={"query": query, "pageSize": 1},
            timeout=5
        )
        if response.status_code == 200:
            data = response.json()
            if data.get('foods'):
                return data['foods'][0]
    except Exception as e:
        print(f"Error searching USDA: {e}")
    return None


def get_usda_food_details(fdc_id):
    """Get detailed nutrition information for a food."""
    if not USDA_MOCK_URL:
        return None

    try:
        response = requests.get(
            f"{USDA_MOCK_URL}/fdc/v1/food/{fdc_id}",
            timeout=5
        )
        if response.status_code == 200:
            return response.json()
    except Exception as e:
        print(f"Error getting USDA food details: {e}")
    return None


def extract_nutrition_from_usda(food_data):
    """Extract nutrition values from USDA food data."""
    nutrition = {
        "calories": 0,
        "protein_g": 0,
        "carbohydrates_g": 0,
        "fat_g": 0,
        "fiber_g": 0,
        "sugar_g": 0,
        "saturated_fat_g": 0,
        "sodium_mg": 0,
        "cholesterol_mg": 0,
        "vitamin_a_mcg": 0,
        "vitamin_c_mg": 0,
        "vitamin_d_mcg": 0,
        "calcium_mg": 0,
        "iron_mg": 0,
        "potassium_mg": 0
    }

    nutrient_map = {
        "Energy": "calories",
        "Protein": "protein_g",
        "Carbohydrate, by difference": "carbohydrates_g",
        "Total lipid (fat)": "fat_g",
        "Fiber, total dietary": "fiber_g",
        "Sugars, total": "sugar_g",
        "Fatty acids, total saturated": "saturated_fat_g",
        "Sodium, Na": "sodium_mg",
        "Cholesterol": "cholesterol_mg",
        "Vitamin A, RAE": "vitamin_a_mcg",
        "Vitamin C, total ascorbic acid": "vitamin_c_mg",
        "Vitamin D (D2 + D3)": "vitamin_d_mcg",
        "Calcium, Ca": "calcium_mg",
        "Iron, Fe": "iron_mg",
        "Potassium, K": "potassium_mg"
    }

    for nutrient in food_data.get('foodNutrients', []):
        nutrient_name = nutrient.get('nutrient', {}).get('name') or nutrient.get('nutrientName')
        amount = nutrient.get('amount') or nutrient.get('value', 0)

        if nutrient_name in nutrient_map:
            nutrition[nutrient_map[nutrient_name]] = round(amount, 2)

    return nutrition


def generate_nutrition_with_usda(meal_description):
    """Generate nutrition data using real USDA API."""
    # Try to search for the main food item
    food_search = search_usda_food(meal_description)

    if food_search:
        fdc_id = food_search.get('fdcId')
        food_details = get_usda_food_details(fdc_id)

        if food_details:
            nutrition = extract_nutrition_from_usda(food_details)
            return {
                "analysis": f"Analyzed '{meal_description}' using USDA Food Data Central. "
                           f"Found: {food_details.get('description', 'unknown')}. "
                           f"Note: This is a simplified analysis for development. In production, "
                           f"the AI agent would analyze all components and provide portion-adjusted values.",
                "nutrition": nutrition,
                "raw_usda_data": [food_details]
            }

    # Fallback to mock data if USDA lookup fails
    return generate_mock_nutrition(meal_description)


def generate_mock_nutrition(meal_description):
    """Generate mock nutritional data based on meal description."""
    # Simple heuristic: longer descriptions = more calories
    base_calories = 300 + (len(meal_description) * 2)

    return {
        "analysis": f"Mock analysis: {meal_description} appears to be a typical meal with estimated nutritional content. "
                   f"This is a development mock response. In production, this would be analyzed by AWS Bedrock with USDA data.",
        "nutrition": {
            "calories": base_calories,
            "protein_g": round(base_calories * 0.15 / 4, 1),
            "carbohydrates_g": round(base_calories * 0.50 / 4, 1),
            "fat_g": round(base_calories * 0.35 / 9, 1),
            "fiber_g": 8.0,
            "sugar_g": 12.0,
            "saturated_fat_g": 5.0,
            "sodium_mg": 650.0,
            "cholesterol_mg": 45.0,
            "vitamin_a_mcg": 350.0,
            "vitamin_c_mg": 25.0,
            "vitamin_d_mcg": 2.5,
            "calcium_mg": 200.0,
            "iron_mg": 3.5,
            "potassium_mg": 450.0
        },
        "raw_usda_data": [
            {
                "fdcId": "123456",
                "description": f"Mock USDA data for: {meal_description}",
                "dataType": "Survey (FNDDS)",
                "foodNutrients": [
                    {"nutrientId": 1008, "nutrientName": "Energy", "value": base_calories, "unitName": "kcal"},
                    {"nutrientId": 1003, "nutrientName": "Protein", "value": round(base_calories * 0.15 / 4, 1), "unitName": "g"}
                ]
            }
        ]
    }


def generate_chat_response(question, meal_count):
    """Generate mock chat response."""
    return f"Mock chat response: Based on your {meal_count} meals, here's what I can tell you about '{question}'. " \
           f"This is a development mock response. In production, Claude Sonnet would provide detailed insights " \
           f"based on your actual meal history data."


@app.route('/health', methods=['GET'])
def health():
    """Health check endpoint."""
    return jsonify({"status": "healthy", "service": "mock-ai"}), 200


@app.route('/invoke-agent', methods=['POST'])
def invoke_agent():
    """
    Mock Bedrock InvokeInlineAgent endpoint.
    Accepts prompts and returns mock nutritional analysis or chat responses.
    """
    data = request.get_json()

    if not data or 'prompt' not in data:
        return jsonify({"error": "prompt is required"}), 400

    prompt = data['prompt']

    # Determine if this is a meal analysis or chat request
    if 'MEAL HISTORY' in prompt and 'USER QUESTION:' in prompt:
        # This is a chat request
        question_match = re.search(r'USER QUESTION: (.+?)(?:\n|$)', prompt)
        question = question_match.group(1) if question_match else "unknown"

        meal_count_match = re.search(r'MEAL HISTORY \((\d+) meals\)', prompt)
        meal_count = int(meal_count_match.group(1)) if meal_count_match else 0

        response = generate_chat_response(question, meal_count)
    else:
        # This is a meal analysis request
        meal_description = extract_meal_description(prompt)
        # Use real USDA data if available, otherwise fall back to mock
        if USDA_MOCK_URL:
            response_data = generate_nutrition_with_usda(meal_description)
        else:
            response_data = generate_mock_nutrition(meal_description)
        response = json.dumps(response_data, indent=2)

    return jsonify({
        "response": response,
        "stopReason": "end_turn",
        "trace": {
            "enabled": True,
            "traces": []
        }
    }), 200


@app.route('/converse', methods=['POST'])
def converse():
    """
    Mock Bedrock Converse endpoint.
    Alternative API format.
    """
    data = request.get_json()

    if not data or 'messages' not in data:
        return jsonify({"error": "messages are required"}), 400

    # Extract the last user message
    user_messages = [msg for msg in data['messages'] if msg.get('role') == 'user']
    if not user_messages:
        return jsonify({"error": "No user message found"}), 400

    last_message = user_messages[-1].get('content', [{}])[0].get('text', '')

    # Generate response similar to invoke-agent
    meal_description = extract_meal_description(last_message)
    if USDA_MOCK_URL:
        response_data = generate_nutrition_with_usda(meal_description)
    else:
        response_data = generate_mock_nutrition(meal_description)

    return jsonify({
        "output": {
            "message": {
                "role": "assistant",
                "content": [
                    {
                        "text": json.dumps(response_data, indent=2)
                    }
                ]
            }
        },
        "stopReason": "end_turn",
        "usage": {
            "inputTokens": 100,
            "outputTokens": 200,
            "totalTokens": 300
        }
    }), 200


if __name__ == '__main__':
    print(f"Starting mock AI service on port {PORT}")
    print("This service mocks AWS Bedrock for local development")
    if USDA_MOCK_URL:
        print(f"Using USDA service at: {USDA_MOCK_URL}")
        print("Will fetch real nutrition data from USDA Food Data Central")
    else:
        print("USDA service not configured - using mock nutrition data")
    app.run(host='0.0.0.0', port=PORT, debug=True)
