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

**Important**: The `nbd-client` tool requires the Linux NBD kernel module and will **not work on macOS or Windows**. You must test on a native Linux system.

### Complete Testing Setup (macOS/Windows Users)

#### Step 1: Start MinIO (S3-compatible storage)

```bash
# Run MinIO in Docker
docker run -d -p 9000:9000 -p 9001:9001 \
  --name minio \
  -e MINIO_ROOT_USER=minioadmin \
  -e MINIO_ROOT_PASSWORD=minioadmin \
  minio/minio server /data --console-address ":9001"

# MinIO Console: http://localhost:9001 (login: minioadmin/minioadmin)
```

#### Step 2: Configure and Start NBD Server

```bash
# Set environment variables
export S3_ENDPOINT=http://localhost:9000
export S3_BUCKET=nbd-storage
export AWS_ACCESS_KEY_ID=minioadmin
export AWS_SECRET_ACCESS_KEY=minioadmin
export S3_REGION=us-east-1
export DEVICE_SIZE=1073741824  # 1GB

# Build and run the server
go build -o nbd-server
./nbd-server
```

You should see:
```
NBD server listening on port 10809
Server supports arbitrary export names - clients can connect with any export
```

#### Step 3: Create Linux VM with Multipass

Since nbd-client requires Linux, use Multipass to create a lightweight Ubuntu VM:

```bash
# Install Multipass (if not already installed)
# macOS: brew install multipass
# Windows: Download from https://multipass.run

# Launch Ubuntu VM
multipass launch --name nbd-test --cpus 2 --memory 2G --disk 10G

# Get the VM's IP (save this, you'll need it)
multipass info nbd-test

# Shell into the VM
multipass shell nbd-test
```

#### Step 4: Inside the Linux VM - Install NBD Client

```bash
# Update package list
sudo apt update

# Install nbd-client
sudo apt install -y nbd-client

# Load the NBD kernel module
sudo modprobe nbd

# Verify module loaded
lsmod | grep nbd
```

#### Step 5: Connect to NBD Server

**Important**: Get your host machine's IP address that the VM can reach:
- **macOS**: The VM can use the gateway IP shown in `multipass info nbd-test`
- Usually something like `192.168.64.1` or run `multipass exec nbd-test -- ip route | grep default`

```bash
# Inside the VM - connect to NBD server
# Replace <HOST_IP> with your Mac's IP (e.g., 192.168.64.1)
sudo nbd-client -N my-test-disk <HOST_IP> 10809 /dev/nbd0

# You should see:
# Negotiation: ..size = 1024MB
# Connected /dev/nbd0
```

#### Step 6: Use the NBD Device

```bash
# Create a filesystem
sudo mkfs.ext4 /dev/nbd0

# Create mount point and mount
sudo mkdir -p /mnt/nbd
sudo mount /dev/nbd0 /mnt/nbd

# Write some test data
sudo bash -c 'echo "Hello from NBD!" > /mnt/nbd/test.txt'
sudo bash -c 'echo "This data is stored in S3!" > /mnt/nbd/s3data.txt'

# Read it back
sudo cat /mnt/nbd/test.txt
# Output: Hello from NBD!

# Create some files to test persistence
sudo bash -c 'for i in {1..10}; do echo "File $i" > /mnt/nbd/file$i.txt; done'
sudo ls -la /mnt/nbd/
```

#### Step 7: Test Persistence

```bash
# Unmount and disconnect
sudo umount /mnt/nbd
sudo nbd-client -d /dev/nbd0

# Reconnect to the SAME export name
sudo nbd-client -N my-test-disk <HOST_IP> 10809 /dev/nbd0

# Remount
sudo mount /dev/nbd0 /mnt/nbd

# Verify data persisted
sudo cat /mnt/nbd/test.txt
# Output: Hello from NBD!

sudo ls -la /mnt/nbd/
# All 10 files should still be there!
```

#### Step 8: Test Multiple Independent Exports

```bash
# Connect a second export with a different name
sudo nbd-client -N database-disk <HOST_IP> 10809 /dev/nbd1
sudo mkfs.ext4 /dev/nbd1
sudo mkdir -p /mnt/nbd1
sudo mount /dev/nbd1 /mnt/nbd1

# Write to second export
sudo bash -c 'echo "Database export" > /mnt/nbd1/db.txt'

# Verify they're independent
sudo cat /mnt/nbd/test.txt   # "Hello from NBD!"
sudo cat /mnt/nbd1/db.txt    # "Database export"

# Each export is completely isolated!
```

#### Step 9: Verify S3 Storage

Check MinIO to see the chunks stored in S3:

```bash
# Open MinIO Console in your browser
open http://localhost:9001

# Login: minioadmin / minioadmin
# Navigate to the "nbd-storage" bucket
# You should see objects like:
# - my-test-disk.chunk.0
# - my-test-disk.chunk.1
# - database-disk.chunk.0
```

### Cleanup

```bash
# Inside VM - unmount and disconnect
sudo umount /mnt/nbd /mnt/nbd1
sudo nbd-client -d /dev/nbd0
sudo nbd-client -d /dev/nbd1

# Exit VM
exit

# On host - stop VM
multipass stop nbd-test

# Optionally delete VM
multipass delete nbd-test
multipass purge

# Stop MinIO
docker stop minio
docker rm minio
```

### Quick Reference: Getting Host IP for VM

```bash
# Method 1: Check VM's default gateway (this is your host)
multipass exec nbd-test -- ip route | grep default | awk '{print $3}'

# Method 2: Check multipass network
multipass info nbd-test | grep IPv4

# The gateway shown is typically your host's IP
```

### Testing on Native Linux

If you're already on Linux:

```bash
# Install nbd-client
sudo apt install nbd-client  # Debian/Ubuntu
sudo yum install nbd          # RHEL/CentOS

# Load kernel module
sudo modprobe nbd

# Connect (assuming server on localhost)
sudo nbd-client -N my-disk localhost 10809 /dev/nbd0

# Use as shown above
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
