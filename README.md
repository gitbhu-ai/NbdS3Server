# NBD Server with S3 Backend

A Network Block Device (NBD) server implementation in Go that persists block device data to S3-compatible storage.

## Overview

This NBD server implements the NBD protocol and provides:
- **NBD Handshake**: Client negotiation and export discovery
- **Read Operations**: Read data from the block device
- **Write Operations**: Write data to the block device
- **Flush Operations**: Persist dirty data to S3 storage

The server uses a chunked storage approach (4MB chunks) with in-memory caching for performance, and lazily loads/stores chunks to S3 as needed.

## Architecture

### Components

1. **S3 Backend** (`backend/s3backend.go`)
   - Implements the NBD backend interface (ReadAt, WriteAt, Size, Sync)
   - Uses 4MB chunk size for efficient S3 operations
   - In-memory caching with dirty tracking
   - Lazy loading of chunks from S3
   - Batch flushing of dirty chunks

2. **Configuration** (`config/config.go`)
   - Environment-based configuration
   - Sensible defaults for development

3. **Main Server** (`main.go`)
   - TCP listener for NBD clients
   - S3 client initialization
   - Graceful shutdown handling
   - Per-connection NBD protocol handling

## Configuration

Set these environment variables:

| Variable | Description | Default | Required |
|----------|-------------|---------|----------|
| `NBD_PORT` | Port for NBD server | `10809` | No |
| `S3_ENDPOINT` | S3 endpoint URL (for S3-compatible services) | `""` | No |
| `S3_REGION` | AWS region | `us-east-1` | No |
| `S3_BUCKET` | S3 bucket name | `nbd-storage` | Yes |
| `S3_KEY` | Base key for block device chunks | `block-device` | No |
| `AWS_ACCESS_KEY_ID` | AWS access key | `""` | Conditional* |
| `AWS_SECRET_ACCESS_KEY` | AWS secret key | `""` | Conditional* |
| `DEVICE_SIZE` | Virtual device size in bytes | `1073741824` (1GB) | No |
| `EXPORT_NAME` | NBD export name | `default` | No |

*Required unless using IAM roles or other AWS credential providers

## Usage

### Building

```bash
go build -o nbd-server
```

### Running

```bash
# Set required environment variables
export S3_BUCKET=my-nbd-storage
export AWS_ACCESS_KEY_ID=your-access-key
export AWS_SECRET_ACCESS_KEY=your-secret-key

# Optional: Use MinIO or other S3-compatible storage
export S3_ENDPOINT=http://localhost:9000

# Run the server
./nbd-server
```

### Connecting a Client

On Linux, use the `nbd-client` tool:

```bash
# Install nbd-client (if not already installed)
sudo apt-get install nbd-client

# Connect to the NBD server
sudo nbd-client -N default localhost 10809 /dev/nbd0

# Now you can use /dev/nbd0 as a block device
sudo mkfs.ext4 /dev/nbd0
sudo mount /dev/nbd0 /mnt/nbd

# Disconnect when done
sudo nbd-client -d /dev/nbd0
```

## How It Works

### Storage Model

The block device is divided into 4MB chunks. Each chunk is stored as a separate object in S3:
- Object key pattern: `{S3_KEY}.chunk.{chunk_index}`
- Example: `block-device.chunk.0`, `block-device.chunk.1`, etc.

### Performance Optimizations

1. **Chunking**: 4MB chunks balance memory usage with S3 request efficiency
2. **Caching**: Chunks are cached in memory to avoid repeated S3 reads
3. **Lazy Loading**: Chunks are only loaded from S3 when accessed
4. **Dirty Tracking**: Only modified chunks are written back to S3
5. **Batch Flushing**: Multiple dirty chunks flushed during sync operations

### NBD Protocol Support

- **Handshake Phase**: Negotiates capabilities and exports
- **CMD_READ**: Reads data at specified offset
- **CMD_WRITE**: Writes data at specified offset
- **CMD_FLUSH**: Syncs dirty chunks to S3

## Development

### Project Structure

```
.
├── backend/
│   └── s3backend.go       # S3 backend implementation
├── config/
│   └── config.go          # Configuration management
├── main.go                # Server entry point
├── go.mod                 # Go module definition
└── README.md              # This file
```

### Dependencies

- `github.com/pojntfx/go-nbd`: Pure Go NBD protocol implementation
- `github.com/aws/aws-sdk-go-v2`: AWS SDK for S3 operations

## Testing

For development/testing, you can use MinIO (S3-compatible storage):

```bash
# Run MinIO
docker run -p 9000:9000 -p 9001:9001 \
  -e MINIO_ROOT_USER=minioadmin \
  -e MINIO_ROOT_PASSWORD=minioadmin \
  minio/minio server /data --console-address ":9001"

# Configure NBD server to use MinIO
export S3_ENDPOINT=http://localhost:9000
export S3_BUCKET=nbd-test
export AWS_ACCESS_KEY_ID=minioadmin
export AWS_SECRET_ACCESS_KEY=minioadmin
export S3_REGION=us-east-1
```

## Limitations & Future Improvements

Current implementation:
- Basic NBD protocol support (read, write, flush)
- No support for advanced NBD features (trim, write zeroes)
- Simple caching strategy (consider LRU eviction)
- No compression or deduplication

Potential improvements:
- Add support for NBD_CMD_TRIM and NBD_CMD_WRITE_ZEROES
- Implement LRU cache eviction
- Add metrics and monitoring
- Support for read-only exports
- Compression of chunks before S3 upload
- Deduplication across chunks

## License

This is a demonstration project for a technical assessment.
