package main

import (
        "context"
        "fmt"
        "log"
        "net"
        "os"
        "os/signal"
        "syscall"

        "github.com/aws/aws-sdk-go-v2/aws"
        "github.com/aws/aws-sdk-go-v2/config"
        "github.com/aws/aws-sdk-go-v2/credentials"
        "github.com/aws/aws-sdk-go-v2/service/s3"

        appConfig "nbd-server/config"
        "nbd-server/nbdprotocol"
        nbdServer "nbd-server/server"
)

func main() {
        log.Println("Starting NBD Server...")

        cfg, err := appConfig.LoadConfig()
        if err != nil {
                log.Fatalf("Failed to load config: %v", err)
        }

        log.Printf("Configuration:")
        log.Printf("  Port: %s", cfg.Port)
        log.Printf("  S3 Bucket: %s", cfg.S3Bucket)
        log.Printf("  S3 Key: %s", cfg.S3Key)
        log.Printf("  S3 Region: %s", cfg.S3Region)
        log.Printf("  Device Size: %d bytes (%.2f GB)", cfg.DeviceSize, float64(cfg.DeviceSize)/(1024*1024*1024))
        log.Printf("  Export Name: %s", cfg.ExportName)

        s3Client, err := createS3Client(cfg)
        if err != nil {
                log.Fatalf("Failed to create S3 client: %v", err)
        }

        ensureBucket(s3Client, cfg.S3Bucket)

        exportManager := nbdServer.NewExportManager(s3Client, cfg.S3Bucket, cfg.DeviceSize)

        listener, err := net.Listen("tcp", ":"+cfg.Port)
        if err != nil {
                log.Fatalf("Failed to create listener: %v", err)
        }
        defer listener.Close()

        log.Printf("NBD server listening on port %s", cfg.Port)
        log.Printf("Server supports arbitrary export names - clients can connect with any export")
        log.Printf("Example: nbd-client -N <any-export-name> <host> %s /dev/nbd0", cfg.Port)

        sigChan := make(chan os.Signal, 1)
        signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

        go func() {
                <-sigChan
                log.Println("Received shutdown signal, closing server...")
                listener.Close()
                os.Exit(0)
        }()

        for {
                conn, err := listener.Accept()
                if err != nil {
                        log.Printf("Failed to accept connection: %v", err)
                        continue
                }

                log.Printf("New client connected from %s", conn.RemoteAddr())

                go handleClient(conn, exportManager, cfg)
        }
}

func createS3Client(cfg *appConfig.Config) (*s3.Client, error) {
        ctx := context.Background()

        var awsCfg aws.Config
        var err error

        if cfg.AccessKeyID != "" && cfg.SecretAccessKey != "" {
                awsCfg, err = config.LoadDefaultConfig(ctx,
                        config.WithRegion(cfg.S3Region),
                        config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
                                cfg.AccessKeyID,
                                cfg.SecretAccessKey,
                                "",
                        )),
                )
        } else {
                awsCfg, err = config.LoadDefaultConfig(ctx,
                        config.WithRegion(cfg.S3Region),
                )
        }

        if err != nil {
                return nil, fmt.Errorf("unable to load AWS SDK config: %w", err)
        }

        var s3Client *s3.Client
        if cfg.S3Endpoint != "" {
                s3Client = s3.NewFromConfig(awsCfg, func(o *s3.Options) {
                        o.BaseEndpoint = aws.String(cfg.S3Endpoint)
                        o.UsePathStyle = true
                })
        } else {
                s3Client = s3.NewFromConfig(awsCfg)
        }

        return s3Client, nil
}

func ensureBucket(client *s3.Client, bucket string) {
        ctx := context.Background()
        
        _, err := client.HeadBucket(ctx, &s3.HeadBucketInput{
                Bucket: aws.String(bucket),
        })
        
        if err != nil {
                log.Printf("Bucket %s does not exist or is not accessible, attempting to create...", bucket)
                
                _, err = client.CreateBucket(ctx, &s3.CreateBucketInput{
                        Bucket: aws.String(bucket),
                })
                
                if err != nil {
                        log.Printf("Warning: Could not create bucket %s: %v", bucket, err)
                        log.Printf("Please ensure the bucket exists and credentials have proper permissions")
                } else {
                        log.Printf("Successfully created bucket %s", bucket)
                }
        } else {
                log.Printf("Using existing bucket %s", bucket)
        }
}

func handleClient(conn net.Conn, exportManager *nbdServer.ExportManager, cfg *appConfig.Config) {
        log.Printf("Starting NBD protocol handshake with %s", conn.RemoteAddr())

        lookup := func(exportName string) (nbdprotocol.Backend, error) {
                log.Printf("Client requesting export: '%s'", exportName)
                backend := exportManager.GetOrCreateExport(exportName)
                return backend, nil
        }

        server := nbdprotocol.NewServer(lookup)
        
        if err := server.Handle(conn); err != nil {
                log.Printf("Error handling client %s: %v", conn.RemoteAddr(), err)
        } else {
                log.Printf("Client %s disconnected cleanly", conn.RemoteAddr())
        }
}
