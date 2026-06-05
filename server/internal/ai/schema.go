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

// getNutritionMCPSchema returns the OpenAPI schema for the multi-provider
// nutrition MCP. Two tools, both returning fully-populated nutrition data.
func getNutritionMCPSchema() string {
	return `{
  "openapi": "3.0.0",
  "info": {
    "title": "Nutrition MCP",
    "version": "1.0.0",
    "description": "Multi-provider nutrition lookup (USDA, Open Food Facts, FatSecret). Use lookupByBarcode for UPC scans; use searchByName for food descriptions. Both tools return normalized nutrition values per 100g and a serving-anchored breakdown when known."
  },
  "paths": {
    "/barcode": {
      "post": {
        "operationId": "lookupByBarcode",
        "summary": "Look up nutrition for a packaged food by its UPC/GTIN barcode",
        "description": "Returns the best single match across providers, or null if no provider recognizes the barcode.",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "type": "object",
                "properties": {
                  "barcode": {
                    "type": "string",
                    "description": "GTIN-13 or UPC-12 barcode (digits only)"
                  }
                },
                "required": ["barcode"]
              }
            }
          }
        },
        "responses": {
          "200": {
            "description": "Best match (or null) plus the providers that were tried.",
            "content": {
              "application/json": {
                "schema": {
                  "type": "object",
                  "properties": {
                    "food": {"$ref": "#/components/schemas/NormalizedFood", "nullable": true},
                    "providers_tried": {"type": "array", "items": {"type": "string"}},
                    "degraded": {"type": "boolean"}
                  }
                }
              }
            }
          }
        }
      }
    },
    "/search": {
      "post": {
        "operationId": "searchByName",
        "summary": "Search for a food by free-text name and get nutrition for the top matches",
        "description": "Returns up to maxResults normalized matches. Pass hint to steer routing when you have context (generic/branded/restaurant).",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "type": "object",
                "properties": {
                  "query": {"type": "string", "description": "Free-text food description, e.g. 'chicken breast, grilled'"},
                  "hint": {"type": "string", "enum": ["", "generic", "branded", "restaurant"], "description": "Optional routing hint."},
                  "maxResults": {"type": "integer", "default": 3, "minimum": 1, "maximum": 10}
                },
                "required": ["query"]
              }
            }
          }
        },
        "responses": {
          "200": {
            "description": "Top normalized matches plus a count of which providers contributed.",
            "content": {
              "application/json": {
                "schema": {
                  "type": "object",
                  "properties": {
                    "foods": {"type": "array", "items": {"$ref": "#/components/schemas/NormalizedFood"}},
                    "provider_mix": {"type": "object", "additionalProperties": {"type": "integer"}},
                    "degraded": {"type": "boolean"}
                  }
                }
              }
            }
          }
        }
      }
    }
  },
  "components": {
    "schemas": {
      "NormalizedFood": {
        "type": "object",
        "properties": {
          "source": {"type": "string", "enum": ["usda", "off", "fatsecret"]},
          "source_id": {"type": "string"},
          "name": {"type": "string"},
          "brand": {"type": "string"},
          "food_type": {"type": "string", "enum": ["generic", "branded", "restaurant", "unknown"]},
          "barcode": {"type": "string"},
          "nutrition_per_100g": {"$ref": "#/components/schemas/Nutrients"},
          "serving": {
            "type": "object",
            "nullable": true,
            "properties": {
              "description": {"type": "string"},
              "grams": {"type": "number", "nullable": true},
              "nutrition": {"$ref": "#/components/schemas/Nutrients"}
            }
          },
          "confidence": {"type": "string", "enum": ["high", "medium", "low"]},
          "match_score": {"type": "number"}
        }
      },
      "Nutrients": {
        "type": "object",
        "properties": {
          "kcal": {"type": "number", "nullable": true},
          "protein_g": {"type": "number", "nullable": true},
          "carbs_g": {"type": "number", "nullable": true},
          "fat_g": {"type": "number", "nullable": true},
          "fiber_g": {"type": "number", "nullable": true},
          "sugars_g": {"type": "number", "nullable": true},
          "sodium_mg": {"type": "number", "nullable": true},
          "saturated_fat_g": {"type": "number", "nullable": true}
        }
      }
    }
  }
}`
}
