# Contributing to Nutrits

Thank you for your interest in contributing to Nutrits! This document provides guidelines and instructions for contributing to the project.

## Table of Contents

- [Code of Conduct](#code-of-conduct)
- [Getting Started](#getting-started)
- [Development Setup](#development-setup)
- [Development Workflow](#development-workflow)
- [Code Style](#code-style)
- [Testing](#testing)
- [Submitting Changes](#submitting-changes)
- [Project Structure](#project-structure)

## Code of Conduct

- Be respectful and inclusive
- Focus on constructive feedback
- Help others learn and grow
- Keep discussions professional

## Getting Started

### Prerequisites

Ensure you have these tools installed:

- Go 1.25+
- Node.js 18+
- Terraform 1.5+
- AWS CLI 2.x
- Git

Optional but recommended:
- `gofumpt` - Go formatter (`go install mvdan.cc/gofumpt@latest`)
- `golangci-lint` - Go linter ([installation](https://golangci-lint.run/usage/install/))
- `fd` - Fast file finder
- `rg` (ripgrep) - Fast search tool

### Check Your Environment

```bash
make -f Makefile.mattignore check-tools
```

## Development Setup

1. **Fork and clone the repository**

```bash
git clone <your-fork-url>
cd nutrits
```

2. **Install dependencies**

```bash
make -f Makefile.mattignore install-deps
```

3. **Set up AWS credentials**

```bash
aws configure
# Or use AWS SSO, environment variables, etc.
```

4. **Set up Terraform variables**

```bash
cd tf
cp terraform.tfvars.example terraform.tfvars
# Edit terraform.tfvars with your settings
```

5. **Get a USDA API key**

Sign up at [USDA Food Data Central](https://fdc.nal.usda.gov/api-key-signup.html)

## Development Workflow

### Working on a Feature

1. **Create a feature branch**

```bash
git checkout -b feature/your-feature-name
```

2. **Make your changes**

Follow the code style guidelines below.

3. **Test your changes**

```bash
# Run all tests
make -f Makefile.mattignore test

# Test specific components
make -f Makefile.mattignore server-test
```

4. **Format and lint**

```bash
# Format code
make -f Makefile.mattignore fmt

# Run linters
make -f Makefile.mattignore lint
```

5. **Commit your changes**

```bash
git add .
git commit -m "feat: add new feature"
```

Use conventional commit messages:
- `feat:` - New feature
- `fix:` - Bug fix
- `docs:` - Documentation changes
- `refactor:` - Code refactoring
- `test:` - Adding or updating tests
- `chore:` - Maintenance tasks

6. **Push and create PR**

```bash
git push origin feature/your-feature-name
```

Then create a Pull Request on GitHub.

## Code Style

### Go Code

**Formatting**:
- Use `gofumpt` for formatting (stricter than `gofmt`)
- Run: `make -f Makefile.mattignore server-fmt`

**Guidelines**:
- Keep functions small (< 50 lines when possible)
- Use meaningful variable names
- Add comments for exported functions
- Handle errors explicitly
- Use structured logging (`slog`)
- Avoid global variables

**Example**:

```go
// ProcessMeal analyzes a meal and returns nutritional data.
func ProcessMeal(ctx context.Context, description string) (*NutritionalData, error) {
    logger := slog.Default()

    if description == "" {
        return nil, errors.New("description is required")
    }

    // Process the meal...
    data, err := analyzeMeal(ctx, description)
    if err != nil {
        logger.Error("Failed to analyze meal", "error", err)
        return nil, fmt.Errorf("analyze meal: %w", err)
    }

    return data, nil
}
```

**Linting**:
- Use `golangci-lint` (existing config in `.golangci.yml`)
- Run: `make -f Makefile.mattignore server-lint`
- Fix issues before committing

### JavaScript/Vue Code

**Formatting**:
- Use ESLint with Vue plugin
- Run: `make -f Makefile.mattignore ui-lint`

**Guidelines**:
- Use modern ES6+ syntax
- Prefer `const` over `let`, avoid `var`
- Use async/await over callbacks
- Keep components focused on one responsibility
- Use Vue 3 Composition API when beneficial

**Example**:

```javascript
// Good
const fetchMealHistory = async () => {
  try {
    const response = await api.get('/meals')
    meals.value = response.data
  } catch (error) {
    console.error('Failed to fetch meals:', error)
    showError('Could not load meal history')
  }
}

// Avoid
function fetchMealHistory() {
  api.get('/meals').then(function(response) {
    meals.value = response.data
  }).catch(function(error) {
    console.error(error)
  })
}
```

### Terraform

**Style**:
- Use consistent naming conventions
- Group related resources in separate files
- Add comments for complex configurations
- Use variables for reusable values

## Testing

### Backend Tests

**Writing Tests**:

```go
func TestProcessMeal(t *testing.T) {
    tests := []struct {
        name        string
        description string
        want        *NutritionalData
        wantErr     bool
    }{
        {
            name:        "valid meal",
            description: "chicken breast",
            want:        &NutritionalData{Calories: 165},
            wantErr:     false,
        },
        {
            name:        "empty description",
            description: "",
            want:        nil,
            wantErr:     true,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := ProcessMeal(context.Background(), tt.description)
            if (err != nil) != tt.wantErr {
                t.Errorf("ProcessMeal() error = %v, wantErr %v", err, tt.wantErr)
                return
            }
            if !reflect.DeepEqual(got, tt.want) {
                t.Errorf("ProcessMeal() = %v, want %v", got, tt.want)
            }
        })
    }
}
```

**Running Tests**:

```bash
# All tests
cd server && go test -v ./...

# With coverage
cd server && go test -v -race -coverprofile=coverage.out ./...

# View coverage
go tool cover -html=coverage.out
```

### Frontend Tests

```bash
cd ui
npm run test  # (when configured)
```

## Submitting Changes

### Pull Request Checklist

Before submitting a PR, ensure:

- [ ] Code follows style guidelines
- [ ] Tests pass (`make -f Makefile.mattignore test`)
- [ ] Linting passes (`make -f Makefile.mattignore lint`)
- [ ] Code is formatted (`make -f Makefile.mattignore fmt`)
- [ ] New code has tests
- [ ] Documentation is updated
- [ ] Commit messages are clear
- [ ] Branch is up to date with main

### PR Description Template

```markdown
## Description
Brief description of changes

## Type of Change
- [ ] Bug fix
- [ ] New feature
- [ ] Breaking change
- [ ] Documentation update

## Testing
How has this been tested?

## Checklist
- [ ] Tests pass
- [ ] Linting passes
- [ ] Documentation updated
- [ ] No breaking changes (or documented)
```

## Project Structure

Understanding the codebase:

```
nutrits/
├── server/              # Go backend
│   ├── main.go         # Main Lambda handler (authentication, routing, meal analysis)
│   ├── main_test.go    # Tests
│   ├── cmd/
│   │   ├── usda-mcp/   # USDA API bridge Lambda
│   │   └── hash-password/  # CLI utility
│   └── Makefile        # Build tasks
│
├── ui/                 # Vue.js frontend
│   ├── src/
│   │   ├── App.vue     # Main app component
│   │   ├── components/ # Vue components
│   │   └── services/   # API client
│   └── package.json
│
├── tf/                 # Terraform infrastructure
│   ├── main.tf         # Provider config
│   ├── lambda.tf       # Lambda resources
│   ├── aurora.tf       # Database
│   ├── api_gateway.tf  # API Gateway
│   ├── networking.tf   # VPC, subnets
│   └── ...
│
├── ARCHITECTURE.md     # Architecture documentation
├── CONTRIBUTING.md     # This file
├── README.md           # Project overview
└── Makefile.mattignore # Development tasks
```

## Common Development Tasks

```bash
# Format all code
make -f Makefile.mattignore fmt

# Run all linters
make -f Makefile.mattignore lint

# Run all tests
make -f Makefile.mattignore test

# Build all components
make -f Makefile.mattignore build

# Clean build artifacts
make -f Makefile.mattignore clean

# Start UI development server
make -f Makefile.mattignore ui-dev

# Build specific component
make -f Makefile.mattignore server-build
make -f Makefile.mattignore ui-build
```

## Architecture Guidelines

### When Adding New Endpoints

1. Define request/response types
2. Add handler function in `server/main.go`
3. Register route in `handleRequest()`
4. Add authentication if needed (`withAuth`)
5. Add tests
6. Update API documentation

### When Adding New Database Tables

1. Update `tf/init_db.sql`
2. Add Go struct types
3. Create migration script
4. Update documentation

### When Adding New Infrastructure

1. Create new `.tf` file or add to existing
2. Use variables for configuration
3. Add outputs if needed
4. Document in ARCHITECTURE.md
5. Test with `terraform plan`

## Getting Help

- **Documentation**: Check README.md and ARCHITECTURE.md
- **Issues**: Search existing GitHub issues
- **Questions**: Open a discussion or issue

## Recognition

Contributors will be recognized in the project README.

---

Thank you for contributing to Nutrits! 🥗
