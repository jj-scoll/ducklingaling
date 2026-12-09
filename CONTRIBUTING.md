# Contributing to Ducklingaling

Thank you for your interest in contributing to Ducklingaling! This document provides guidelines and instructions for contributing.

## Getting Started

### Prerequisites

- Go 1.21+ with CGO enabled
- Python 3.9+ (for Python client development)
- [Task](https://taskfile.dev/) (recommended task runner)

### Setting Up the Development Environment

```bash
# Clone the repository
git clone https://github.com/jj-scoll/ducklingaling.git
cd ducklingaling

# Build the server
task build

# Run tests
task test
```

For Python client development:

```bash
cd python

# Install with development dependencies
pip install -e ".[dev]"

# Run tests
pytest
```

## Code Style

### Go

- Follow standard Go conventions and idioms
- Run `task fmt` before committing to format code
- Run `task lint` to check for issues (uses golangci-lint)
- All exported functions and types should have documentation comments

### Python

- Follow PEP 8 style guidelines
- Use type hints for all function signatures
- Run `ruff check .` to lint code
- Run `ruff format .` to format code
- All public functions and classes should have docstrings

## Making Changes

### Branch Naming

Use descriptive branch names:
- `feature/add-copy-protocol` - New features
- `fix/connection-timeout` - Bug fixes
- `docs/update-readme` - Documentation changes
- `refactor/simplify-cache` - Code refactoring

### Commit Messages

Write clear, descriptive commit messages:

```
feat: add COPY protocol support

- Implement COPY FROM STDIN for bulk imports
- Add COPY TO STDOUT for exports
- Update compatibility docs
```

Use conventional commit prefixes:
- `feat:` - New features
- `fix:` - Bug fixes
- `docs:` - Documentation changes
- `refactor:` - Code refactoring
- `test:` - Test additions or changes
- `chore:` - Maintenance tasks

### Testing

- Add tests for new functionality
- Ensure all existing tests pass before submitting
- For Go: `task test` or `task test:race` for race detection
- For Python: `pytest` or `pytest -m "not integration"` for unit tests only

### Pull Request Process

1. Fork the repository and create your branch from `master`
2. Make your changes following the code style guidelines
3. Add or update tests as needed
4. Update documentation if you're changing behavior
5. Run the full test suite to ensure nothing is broken
6. Submit a pull request with a clear description of changes

## Project Structure

```
cmd/ducklingaling/     # CLI entry point
internal/
  pgwire/              # PostgreSQL wire protocol implementation
  engine/              # DuckDB query engine and caching
  config/              # Configuration management
  admin/               # Admin web UI
python/                # Python client library
  src/ducklingaling/   # Library source code
  tests/               # Test suite
docs/                  # Documentation
deploy/                # Deployment configurations
```

## Development Commands

### Go (Server)

```bash
task build           # Build the server
task test            # Run tests
task test:race       # Run tests with race detector
task lint            # Run linter
task fmt             # Format code
task serve:dev       # Run development server
```

### Python (Client)

```bash
cd python
pytest                        # Run all tests
pytest tests/unit/            # Run unit tests only
pytest -m integration         # Run integration tests only
ruff check .                  # Lint code
ruff format .                 # Format code
```

## Reporting Issues

When reporting issues, please include:

1. A clear description of the problem
2. Steps to reproduce
3. Expected vs actual behavior
4. Version information (Ducklingaling version, Go/Python version, OS)
5. Relevant logs or error messages

## Getting Help

- Open an issue for bugs or feature requests
- Check existing issues before creating new ones
- For questions, use GitHub Discussions if available

## License

By contributing to Ducklingaling, you agree that your contributions will be licensed under the MIT License.
