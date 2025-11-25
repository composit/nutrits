#!/usr/bin/env python3
"""
Mock Bedrock AI service for local development.
Returns canned nutritional analysis responses.
"""

import json
import os
from flask import Flask, request, jsonify
import re

app = Flask(__name__)
PORT = int(os.environ.get('PORT', 8081))


def extract_meal_description(prompt):
    """Extract meal description from the prompt."""
    match = re.search(r'following meal: "([^"]+)"', prompt)
    if match:
        return match.group(1)
    return "unknown meal"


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
    app.run(host='0.0.0.0', port=PORT, debug=True)
