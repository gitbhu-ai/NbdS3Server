package backend

import (
        "bytes"
        "context"
        "errors"
        "fmt"
        "io"
        "sync"

        "github.com/aws/aws-sdk-go-v2/aws"
        "github.com/aws/aws-sdk-go-v2/service/s3"
        "github.com/aws/aws-sdk-go-v2/service/s3/types"
)

const (
        ChunkSize = 4 * 1024 * 1024 // 4MB chunks
)

type chunkEntry struct {
        data     []byte
        dirty    bool
        loadErr  error
        mu       sync.Mutex
}

type S3Backend struct {
        client      *s3.Client
        bucket      string
        key         string
        size        int64
        chunks      map[int64]*chunkEntry
        chunksMutex sync.Mutex
}

func NewS3Backend(client *s3.Client, bucket, key string, size int64) *S3Backend {
        return &S3Backend{
                client: client,
                bucket: bucket,
                key:    key,
                size:   size,
                chunks: make(map[int64]*chunkEntry),
        }
}

func (b *S3Backend) chunkIndex(offset int64) int64 {
        return offset / ChunkSize
}

func (b *S3Backend) chunkOffset(offset int64) int64 {
        return offset % ChunkSize
}

func (b *S3Backend) getOrLoadChunk(ctx context.Context, chunkIdx int64) (*chunkEntry, error) {
        b.chunksMutex.Lock()
        entry, ok := b.chunks[chunkIdx]
        if ok {
                b.chunksMutex.Unlock()
                entry.mu.Lock()
                defer entry.mu.Unlock()
                if entry.loadErr != nil {
                        return nil, entry.loadErr
                }
                return entry, nil
        }
        
        entry = &chunkEntry{
                data:    make([]byte, ChunkSize),
                dirty:   false,
                loadErr: nil,
        }
        entry.mu.Lock()
        b.chunks[chunkIdx] = entry
        b.chunksMutex.Unlock()

        chunkKey := fmt.Sprintf("%s.chunk.%d", b.key, chunkIdx)
        
        input := &s3.GetObjectInput{
                Bucket: aws.String(b.bucket),
                Key:    aws.String(chunkKey),
        }

        result, err := b.client.GetObject(ctx, input)
        if err != nil {
                var notFound *types.NoSuchKey
                if errors.As(err, &notFound) {
                        entry.mu.Unlock()
                        return entry, nil
                }
                
                loadErr := fmt.Errorf("failed to load chunk %d from S3: %w", chunkIdx, err)
                entry.loadErr = loadErr
                entry.mu.Unlock()
                
                b.chunksMutex.Lock()
                delete(b.chunks, chunkIdx)
                b.chunksMutex.Unlock()
                return nil, loadErr
        }
        defer result.Body.Close()

        n, err := io.ReadFull(result.Body, entry.data)
        if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
                loadErr := fmt.Errorf("failed to read chunk %d data: %w", chunkIdx, err)
                entry.loadErr = loadErr
                entry.mu.Unlock()
                
                b.chunksMutex.Lock()
                delete(b.chunks, chunkIdx)
                b.chunksMutex.Unlock()
                return nil, loadErr
        }
        
        if n < ChunkSize {
                for i := n; i < ChunkSize; i++ {
                        entry.data[i] = 0
                }
        }

        entry.mu.Unlock()
        return entry, nil
}

func (b *S3Backend) saveChunk(ctx context.Context, chunkIdx int64, entry *chunkEntry) error {
        entry.mu.Lock()
        if !entry.dirty {
                entry.mu.Unlock()
                return nil
        }
        
        chunkData := make([]byte, len(entry.data))
        copy(chunkData, entry.data)
        entry.dirty = false
        entry.mu.Unlock()

        chunkKey := fmt.Sprintf("%s.chunk.%d", b.key, chunkIdx)
        
        input := &s3.PutObjectInput{
                Bucket: aws.String(b.bucket),
                Key:    aws.String(chunkKey),
                Body:   bytes.NewReader(chunkData),
        }

        _, err := b.client.PutObject(ctx, input)
        if err != nil {
                entry.mu.Lock()
                entry.dirty = true
                entry.mu.Unlock()
                return fmt.Errorf("failed to save chunk %d: %w", chunkIdx, err)
        }

        return nil
}

func (b *S3Backend) ReadAt(p []byte, off int64) (n int, err error) {
        ctx := context.Background()
        
        if off >= b.size {
                return 0, io.EOF
        }

        if off+int64(len(p)) > b.size {
                p = p[:b.size-off]
        }

        totalRead := 0
        for totalRead < len(p) {
                chunkIdx := b.chunkIndex(off + int64(totalRead))
                chunkOff := b.chunkOffset(off + int64(totalRead))
                
                entry, err := b.getOrLoadChunk(ctx, chunkIdx)
                if err != nil {
                        return totalRead, err
                }

                toCopy := len(p) - totalRead
                remaining := int(ChunkSize - chunkOff)
                if toCopy > remaining {
                        toCopy = remaining
                }

                entry.mu.Lock()
                copy(p[totalRead:totalRead+toCopy], entry.data[chunkOff:chunkOff+int64(toCopy)])
                entry.mu.Unlock()

                totalRead += toCopy
        }

        return totalRead, nil
}

func (b *S3Backend) WriteAt(p []byte, off int64) (n int, err error) {
        ctx := context.Background()
        
        if off >= b.size {
                return 0, fmt.Errorf("write offset %d exceeds device size %d", off, b.size)
        }

        if off+int64(len(p)) > b.size {
                return 0, fmt.Errorf("write would exceed device size")
        }

        totalWritten := 0
        for totalWritten < len(p) {
                chunkIdx := b.chunkIndex(off + int64(totalWritten))
                chunkOff := b.chunkOffset(off + int64(totalWritten))
                
                entry, err := b.getOrLoadChunk(ctx, chunkIdx)
                if err != nil {
                        return totalWritten, err
                }

                toCopy := len(p) - totalWritten
                remaining := int(ChunkSize - chunkOff)
                if toCopy > remaining {
                        toCopy = remaining
                }

                entry.mu.Lock()
                copy(entry.data[chunkOff:chunkOff+int64(toCopy)], p[totalWritten:totalWritten+toCopy])
                entry.dirty = true
                entry.mu.Unlock()

                totalWritten += toCopy
        }

        return totalWritten, nil
}

func (b *S3Backend) Size() (int64, error) {
        return b.size, nil
}

func (b *S3Backend) Sync() error {
        ctx := context.Background()
        
        b.chunksMutex.Lock()
        dirtyChunks := make(map[int64]*chunkEntry)
        for idx, entry := range b.chunks {
                entry.mu.Lock()
                if entry.dirty {
                        dirtyChunks[idx] = entry
                }
                entry.mu.Unlock()
        }
        b.chunksMutex.Unlock()

        for chunkIdx, entry := range dirtyChunks {
                if err := b.saveChunk(ctx, chunkIdx, entry); err != nil {
                        return err
                }
        }

        return nil
}
