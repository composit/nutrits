// Package ai provides AI integration for nutrition analysis using AWS Bedrock.
package ai

// getUSDAActionSchema returns the OpenAPI schema for USDA nutrition tools
func getUSDAActionSchema() string {
	return `{
		"openapi": "3.0.0",
		"info": {
			"title": "USDA Nutrition API",
			"version": "1.0.0",
			"description": "API for accessing USDA Food Data Central nutrition database"
		},
		"paths": {
			"/search": {
				"post": {
					"operationId": "searchFoods",
					"summary": "Search for food items in USDA database",
					"description": "Search for food items by name or keyword in the USDA Food Data Central database",
					"requestBody": {
						"required": true,
						"content": {
							"application/json": {
								"schema": {
									"type": "object",
									"properties": {
										"query": {
											"type": "string",
											"description": "Food search query (e.g., 'chicken breast', 'apple', 'brown rice')"
										},
										"pageSize": {
											"type": "integer",
											"description": "Number of results to return (default: 5)"
										}
									},
									"required": ["query"]
								}
							}
						}
					},
					"responses": {
						"200": {
							"description": "Search results containing matching food items",
							"content": {
								"application/json": {
									"schema": {
										"type": "object",
										"properties": {
											"foods": {
												"type": "array",
												"items": {
													"type": "object",
													"properties": {
														"fdcId": {"type": "integer", "description": "FDC ID of the food item"},
														"description": {"type": "string", "description": "Description of the food item"},
														"dataType": {"type": "string", "description": "Type of food data"}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
			},
			"/food": {
				"get": {
					"operationId": "getFoodDetails",
					"summary": "Get detailed nutrition information for a food item",
					"description": "Retrieve complete nutritional data for a specific food item by its FDC ID",
					"parameters": [
						{
							"name": "fdcId",
							"in": "header",
							"required": true,
							"description": "The FDC ID of the food item to retrieve",
							"schema": {
								"type": "string"
							}
						}
					],
					"responses": {
						"200": {
							"description": "Detailed nutrition information for the food item",
							"content": {
								"application/json": {
									"schema": {
										"type": "object",
										"properties": {
											"fdcId": {"type": "integer", "description": "FDC ID of the food item"},
											"description": {"type": "string", "description": "Description of the food item"},
											"foodNutrients": {
												"type": "array",
												"description": "List of nutrients and their amounts",
												"items": {
													"type": "object",
													"properties": {
														"nutrient": {
															"type": "object",
															"description": "Nutrient information",
															"properties": {
																"name": {"type": "string", "description": "Name of the nutrient"},
																"unitName": {"type": "string", "description": "Unit of measurement"}
															}
														},
														"amount": {"type": "number", "description": "Amount of the nutrient"}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}`
}
