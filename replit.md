# NBD Server Implementation

## Project Overview
This is a Golang implementation of a Network Block Device (NBD) server that persists data to S3-compatible storage. Created as part of a Replit technical assessment.

## Purpose
Demonstrates understanding of:
- NBD protocol implementation
- Distributed storage systems
- Go concurrent programming
- S3 storage integration

## Architecture
- **Language**: Go 1.24
- **NBD Library**: github.com/pojntfx/go-nbd (pure Go implementation)
- **Storage**: AWS S3 (or S3-compatible services like MinIO)
- **Chunking**: 4MB chunks with lazy loading
- **Caching**: In-memory cache with dirty tracking

## Key Features
1. NBD protocol support (handshake, read, write, flush)
2. S3-backed persistent storage
3. Chunked storage model for efficiency
4. In-memory caching for performance
5. Graceful shutdown handling

## Project Structure
```
├── backend/       - S3 backend implementation
├── config/        - Configuration management
├── main.go        - Server entry point
├── go.mod         - Dependencies
└── README.md      - Documentation
```

## Recent Changes
- 2025-10-27: Initial implementation of NBD server with S3 backend

## Configuration
See .env.example for required environment variables. Key settings:
- S3_BUCKET: Bucket name for storage
- DEVICE_SIZE: Virtual device size in bytes
- NBD_PORT: Server listening port (default 10809)

## Notes
This is a demonstration/assessment project showing implementation of a production-like NBD server that could be used in a containerized environment system.
