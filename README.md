# NBD Server with S3 Backend

A Network Block Device (NBD) server implementation in Go that persists block device data to S3-compatible storage.

## Overview

This NBD server implements the NBD protocol and provides:
- **NBD Handshake**: Client negotiation and export discovery  
- **Read Operations**: Read data from the block device
- **Write Operations**: Write data to the block device
- **Flush Operations**: Persist dirty data to S3 storage
- **Arbitrary Export Names**: Support for unlimited independent virtual disks
- **Concurrent Operations**: Thread-safe handling of multiple clients and requests

The server uses a chunked storage approach (4MB chunks) with in-memory caching for performance, and lazily loads/stores chunks to S3 as needed.

## Key Features

✅ **Arbitrary Export Names** - Create unlimited virtual disks with any name  
✅ **S3 Persistence** - All data stored durably in S3-compatible storage  
✅ **Lazy Loading** - Chunks loaded from S3 only when accessed  
✅ **Thread-Safe** - Concurrent read/write operations supported  
✅ **Flush Semantics** - Proper sync guarantees for data durability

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
| `AWS_ACCESS_KEY_ID` | AWS access key | `""` | Conditional* |
| `AWS_SECRET_ACCESS_KEY` | AWS secret key | `""` | Conditional* |
| `DEVICE_SIZE` | Virtual device size in bytes | `1073741824` (1GB) | No |

*Required unless using IAM roles or other AWS credential providers

**Note**: Export names are dynamically created when clients connect with any name. The `EXPORT_NAME` and `S3_KEY` variables are no longer used - each export name becomes its own S3 key prefix automatically.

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

# Connect to the NBD server with ANY export name
# Each export name creates an independent virtual disk
sudo nbd-client -N my-disk localhost 10809 /dev/nbd0

# Now you can use /dev/nbd0 as a block device
sudo mkfs.ext4 /dev/nbd0
sudo mount /dev/nbd0 /mnt/nbd

# Test: write some files
echo "Hello from NBD!" > /mnt/nbd/test.txt

# Unmount and disconnect
sudo umount /mnt/nbd
sudo nbd-client -d /dev/nbd0

# Reconnect to the SAME export to verify persistence
sudo nbd-client -N my-disk localhost 10809 /dev/nbd0
sudo mount /dev/nbd0 /mnt/nbd
cat /mnt/nbd/test.txt  # Should show "Hello from NBD!"
```

### Multiple Independent Exports

Each export name is completely independent - they're like separate virtual disks:

```bash
# Terminal 1: Create and mount "disk1"
sudo nbd-client -N disk1 localhost 10809 /dev/nbd0
sudo mkfs.ext4 /dev/nbd0
sudo mount /dev/nbd0 /mnt/disk1

# Terminal 2: Create and mount "disk2"  
sudo nbd-client -N disk2 localhost 10809 /dev/nbd1
sudo mkfs.ext4 /dev/nbd1
sudo mount /dev/nbd1 /mnt/disk2

# disk1 and disk2 are completely independent!
```

## How It Works

### Storage Model

The block device is divided into 4MB chunks. Each chunk is stored as a separate object in S3:
- Object key pattern: `{export_name}.chunk.{chunk_index}`
- Example for export "my-disk": `my-disk.chunk.0`, `my-disk.chunk.1`, etc.
- Each export name has its own independent set of chunks in S3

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
├── nbdprotocol/
│   └── handshake.go       # Custom NBD protocol implementation
├── server/
│   └── exportmanager.go   # Dynamic export management
├── main.go                # Server entry point
├── go.mod                 # Go module definition
└── README.md              # This file
```

### Dependencies

- `github.com/aws/aws-sdk-go-v2`: AWS SDK for S3 operations

**Note**: This implementation uses a custom NBD protocol handler (not go-nbd) to support truly arbitrary export names.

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
