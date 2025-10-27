# Testing the NBD Server

This guide shows you how to download and test the NBD server on macOS using Docker.

## Quick Start for macOS

Since NBD requires Linux kernel support, we'll use Docker to test on macOS.

### Prerequisites

1. Install Docker Desktop for Mac
2. Clone or download this repository

### Step 1: Download the Code

You can download this code in several ways:

**Option A: Using git (if you have access to the Repl)**
```bash
# If this is a Replit project, you can clone it
git clone <your-repl-url>
cd nbd-server
```

**Option B: Download files manually**
Download all the project files to a directory on your Mac.

### Step 2: Set Up MinIO (S3-Compatible Storage)

MinIO provides S3-compatible storage that we can run locally:

```bash
# Run MinIO in Docker
docker run -d \
  --name minio \
  -p 9000:9000 \
  -p 9001:9001 \
  -e MINIO_ROOT_USER=minioadmin \
  -e MINIO_ROOT_PASSWORD=minioadmin \
  minio/minio server /data --console-address ":9001"

# Create a bucket for NBD storage
docker exec minio \
  mc alias set local http://localhost:9000 minioadmin minioadmin

docker exec minio \
  mc mb local/nbd-storage
```

You can access the MinIO console at http://localhost:9001 (login: minioadmin/minioadmin)

### Step 3: Build and Run the NBD Server

```bash
# Build the server
go build -o nbd-server .

# Run the server pointing to MinIO
export S3_ENDPOINT=http://host.docker.internal:9000
export S3_BUCKET=nbd-storage
export S3_REGION=us-east-1
export AWS_ACCESS_KEY_ID=minioadmin
export AWS_SECRET_ACCESS_KEY=minioadmin
export NBD_PORT=10809
export DEVICE_SIZE=1073741824  # 1GB

./nbd-server
```

You should see:
```
2025/10/27 20:37:26 Starting NBD Server...
2025/10/27 20:37:26 Configuration:
2025/10/27 20:37:26   Port: 10809
2025/10/27 20:37:26   S3 Bucket: nbd-storage
...
2025/10/27 20:37:26 NBD server listening on port 10809
2025/10/27 20:37:26 Server supports arbitrary export names - clients can connect with any export
```

### Step 4: Test with NBD Client in Docker

Open a new terminal and run an NBD client in a privileged Docker container:

```bash
# Start a privileged Ubuntu container with NBD support
docker run -it --privileged \
  --add-host=host.docker.internal:host-gateway \
  ubuntu:22.04 bash

# Inside the container, install nbd-client
apt-get update
apt-get install -y nbd-client e2fsprogs

# Load the NBD kernel module
modprobe nbd

# Connect to your NBD server running on your Mac
# Use host.docker.internal to reach your Mac from inside Docker
nbd-client -N my-test-disk host.docker.internal 10809 /dev/nbd0

# You should see:
# Negotiation: ..size = 1024MB
# Connected /dev/nbd0
```

### Step 5: Test the Block Device

Still inside the Docker container:

```bash
# Create a filesystem on the NBD device
mkfs.ext4 /dev/nbd0

# Mount it
mkdir /mnt/nbd
mount /dev/nbd0 /mnt/nbd

# Test writing data
echo "Hello from NBD!" > /mnt/nbd/test.txt
echo "This is persisted to S3" > /mnt/nbd/data.txt
mkdir /mnt/nbd/mydir
echo "Files in subdirectories work too" > /mnt/nbd/mydir/nested.txt

# Verify the files
cat /mnt/nbd/test.txt
ls -la /mnt/nbd/
```

### Step 6: Test Persistence

```bash
# Unmount and disconnect
umount /mnt/nbd
nbd-client -d /dev/nbd0

# Reconnect to the SAME export name
nbd-client -N my-test-disk host.docker.internal 10809 /dev/nbd0

# Mount and verify data is still there
mount /dev/nbd0 /mnt/nbd
cat /mnt/nbd/test.txt
cat /mnt/nbd/data.txt
cat /mnt/nbd/mydir/nested.txt

# ✅ Success! Your data persisted to S3!
```

### Step 7: Test Multiple Independent Exports

```bash
# Disconnect from my-test-disk
umount /mnt/nbd
nbd-client -d /dev/nbd0

# Connect to a DIFFERENT export name (creates a new independent disk)
nbd-client -N another-disk host.docker.internal 10809 /dev/nbd1
mkfs.ext4 /dev/nbd1
mount /dev/nbd1 /mnt/nbd2

echo "This is a completely separate disk" > /mnt/nbd2/separate.txt

# Now you have TWO independent virtual disks:
# - my-test-disk with your original files
# - another-disk with new files
```

### Step 8: Verify S3 Storage

Check MinIO to see the actual chunks stored:

1. Go to http://localhost:9001
2. Login with minioadmin/minioadmin
3. Browse the `nbd-storage` bucket
4. You should see files like:
   - `my-test-disk.chunk.0`
   - `my-test-disk.chunk.1`
   - `another-disk.chunk.0`
   - etc.

Each export gets its own set of chunks!

## Troubleshooting

### "Error: Unknown error returned by server"

If you see this error:
```
nbd-client host.docker.internal 10809 /dev/nbd0
Warning: the oldstyle protocol is no longer supported.
Error: Unknown error returned by server.
```

Solution: Always use the `-N` flag to specify an export name:
```bash
nbd-client -N my-disk host.docker.internal 10809 /dev/nbd0
```

### "EOF" errors on server side

This usually means the client disconnected before completing the handshake. Make sure you're using `-N <export-name>` when connecting.

### Can't reach server from Docker

If `host.docker.internal` doesn't work, try using your Mac's actual IP address:

```bash
# Find your IP
ifconfig | grep "inet "

# Then use it instead:
nbd-client -N my-disk 192.168.1.XXX 10809 /dev/nbd0
```

## Testing Scenarios

### Test Concurrent Access

Open multiple terminals and connect different clients to different exports simultaneously to verify thread safety.

### Test Flush Semantics

```bash
# Write data
echo "test" > /mnt/nbd/file.txt

# Force a flush
sync

# The server should flush dirty chunks to S3
# Check server logs for "Saving chunk" messages
```

### Test Large Files

```bash
# Create a large file to test multiple chunks (>4MB)
dd if=/dev/zero of=/mnt/nbd/bigfile bs=1M count=10

# Check server logs - should show multiple chunks being saved
```

## Performance Testing

```bash
# Inside the NBD-mounted directory
time dd if=/dev/zero of=/mnt/nbd/testfile bs=1M count=100
time dd if=/mnt/nbd/testfile of=/dev/null bs=1M

# Compare performance with local disk
```

## Clean Up

```bash
# Inside Docker container
umount /mnt/nbd  # or /mnt/nbd2 if you mounted multiple
nbd-client -d /dev/nbd0
nbd-client -d /dev/nbd1  # if you used nbd1
exit

# On your Mac
docker stop minio
docker rm minio

# Clean up Docker container (it auto-removes when you exit)
```
