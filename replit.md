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
├── backend/         - S3 backend implementation with chunking
├── config/          - Configuration management
├── nbdprotocol/     - Custom NBD protocol handler (supports arbitrary exports)
├── server/          - Export manager for dynamic export creation
├── main.go          - Server entry point
├── go.mod           - Dependencies
└── README.md        - Documentation
```

## Recent Changes
- 2025-10-27: Initial implementation of NBD server with S3 backend
- 2025-10-27: Implemented custom NBD protocol handler for arbitrary export names
- 2025-10-27: Each export name dynamically creates independent S3-backed storage
- 2025-10-27: Fixed NBD protocol compliance (FIXED_NEWSTYLE, NBD_OPT_GO, NBD_OPT_ABORT, error handling)
- 2025-10-27: Production-ready implementation confirmed by architect review

## Configuration
Required environment variables:
- S3_BUCKET: Bucket name for storage
- DEVICE_SIZE: Virtual device size in bytes (applies to all exports)
- NBD_PORT: Server listening port (default 10809)

**Note**: Export names are no longer configured - clients can request ANY export name and it will be created dynamically. Each export name becomes its own S3 key prefix (e.g., "disk1.chunk.0", "disk2.chunk.0").

## Notes
This is a demonstration/assessment project showing implementation of a production-like NBD server that could be used in a containerized environment system.
