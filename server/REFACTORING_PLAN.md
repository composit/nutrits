# Main.go Refactoring Plan

## Current State

The `main.go` file is 1294 lines and contains multiple concerns:
- Request handling and routing
- Authentication (JWT, bcrypt)
- Database operations
- Bedrock agent integration
- Type definitions
- Utility functions
- Context management
- JSON parsing

## Proposed Structure

### 1. `models.go` - Type Definitions (~200 lines)
Move all struct types and constants:
- `Handler`
- `User`, `UserRequest`, `AuthResponse`
- `MealRequest`, `MealAnalysis`, `NutritionalData`
- `ClaudeRequest`, `ClaudeMessage`, `ClaudeResponse`
- `BedrockAgent` types
- All constants (MaxTokens, StatusCodes, etc.)
- Error variables

### 2. `auth.go` - Authentication & Authorization (~150 lines)
Move authentication-related functions:
- `withAuth()` - JWT middleware
- `generateJWT()` - Token generation
- `validateJWT()` - Token validation
- `checkPasswordHash()` - Password verification
- `register()` - User registration handler
- `login()` - User login handler

### 3. `database.go` - Database Operations (~150 lines)
Move database-related functions:
- `initDB()` - Database initialization
- `getDBPassword()` - Secrets Manager integration
- Database query helpers (if extracted)

### 4. `bedrock.go` - Bedrock Agent Integration (~300 lines)
Move Bedrock agent operations:
- `invokeNutritionAgent()` - Agent invocation
- `getUSDAActionSchema()` - Action schema definition
- Bedrock-specific types and helpers

### 5. `handlers.go` - HTTP Request Handlers (~350 lines)
Move HTTP handler functions:
- `handleRequest()` - Main router
- `analyzeMeal()` - Meal analysis handler
- `getMealHistory()` - History retrieval
- `chatMealHistory()` - Chat handler

### 6. `context.go` - Context Management (~50 lines)
Move context-related functions:
- Context key definitions
- `withCorrelationID()`, `getCorrelationID()`
- `withUserID()`, `getUserID()`
- `loggerWithCorrelationID()`

### 7. `utils.go` - Utility Functions (~100 lines)
Move utility functions:
- `jsonString()` - JSON marshaling
- `corsHeaders()` - CORS headers
- `stringPtr()`, `boolPtr()` - Pointer helpers
- `extractJSON()`, `extractNonJSON()` - JSON parsing

### 8. `config.go` - Configuration (~50 lines)
Move configuration functions:
- `validateConfig()` - Environment variable validation
- Configuration constants

### 9. `main.go` - Entry Point (~50 lines)
Keep only:
- Package declaration
- Imports
- `NewHandler()` - Handler initialization
- `main()` - Entry point

## Benefits

1. **Maintainability**: Each file has a single, clear responsibility
2. **Testability**: Easier to write focused unit tests
3. **Readability**: Developers can quickly find relevant code
4. **Collaboration**: Multiple developers can work on different files
5. **Code Navigation**: IDE navigation and search is more efficient

## Migration Strategy

### Phase 1: Create new files (no breaking changes)
1. Create all new `.go` files with extracted code
2. Keep `main.go` with all original code
3. Verify builds and tests pass

### Phase 2: Remove duplicates
1. Remove duplicated code from `main.go`
2. Verify builds and tests pass
3. Run integration tests

### Phase 3: Cleanup
1. Add package-level documentation
2. Update imports
3. Run linters and formatters

## Implementation Notes

- All files will be in the `main` package (Lambda requirement)
- No breaking changes to public API
- Maintain all existing functionality
- Add file-level comments explaining each module's purpose
- Keep related functions together

## Testing

After refactoring:
- [ ] All existing tests pass
- [ ] No regression in functionality
- [ ] Code coverage maintained or improved
- [ ] Linting passes
- [ ] Manual testing of deployment

## Timeline

- **Phase 1**: 1-2 hours (create new files)
- **Phase 2**: 30 minutes (remove duplicates)
- **Phase 3**: 30 minutes (cleanup and documentation)

Total: ~3 hours of focused work

## Risks and Mitigation

**Risk**: Breaking existing functionality
- **Mitigation**: Keep all code identical during move, comprehensive testing

**Risk**: Import cycles
- **Mitigation**: All files in `main` package, no internal imports needed

**Risk**: Lost context during refactor
- **Mitigation**: This plan documents the structure clearly

## Next Steps

1. Get approval for this refactoring plan
2. Create feature branch: `refactor/split-main-file`
3. Implement Phase 1
4. Review and test
5. Implement Phases 2-3
6. Final review and merge
