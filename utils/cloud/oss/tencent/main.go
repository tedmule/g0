package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tencentyun/cos-go-sdk-v5"
)

func main() {
	// 操作参数
	list := flag.Bool("list", false, "列出 Bucket 内容")
	limit := flag.Int("limit", 10, "列出对象时限制文件数量，0 表示不限制")
	upload := flag.String("upload", "", "上传本地文件")
	object := flag.String("object", "", "指定 COS 对象名称")
	prefix := flag.String("prefix", "", "列出对象时指定路径前缀")

	flag.Usage = func() {
		fmt.Print(`
Tencent COS CLI Tool

环境变量配置:
  COS_BUCKET       Bucket 名称
  COS_REGION       COS 地域
  COS_SECRET_ID    腾讯云 SecretId
  COS_SECRET_KEY   腾讯云 SecretKey

操作参数:
  -list            列出 Bucket 文件
  -limit           限制列出的文件数量（默认 100，0 表示不限制）
  -upload          上传本地文件
  -object          指定远程对象名称
  -prefix          指定列表查询前缀

使用示例:

1. 列出默认数量的文件（100 个）:
  cos-tool -list

2. 列出指定数量的文件:
  cos-tool -list -limit 20

3. 列出指定目录:
  cos-tool -list -prefix database/

4. 列出所有文件:
  cos-tool -list -limit 0

5. 上传文件:
  cos-tool -upload ./backup.tar.gz

6. 上传并指定远程路径:
  cos-tool -upload ./backup.tar.gz -object database/backup.tar.gz

7. 查看帮助:
  cos-tool -h
`)
	}

	flag.Parse()

	if *limit < 0 {
		fmt.Println("错误：-limit 不能为负数")
		os.Exit(1)
	}

	// 检查环境变量
	requiredEnv := []string{
		"COS_BUCKET",
		"COS_REGION",
		"COS_SECRET_ID",
		"COS_SECRET_KEY",
	}

	var missing []string

	for _, name := range requiredEnv {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			missing = append(missing, name)
		}
	}

	if len(missing) > 0 {
		fmt.Println("错误：缺少以下环境变量:")
		for _, name := range missing {
			fmt.Printf("  %s\n", name)
		}
		fmt.Println("\n请先配置环境变量，或使用 -h 查看帮助信息")
		os.Exit(1)
	}

	// 检查操作类型
	if !*list && *upload == "" {
		fmt.Println("错误：请指定操作参数 -list 或 -upload")
		flag.Usage()
		os.Exit(1)
	}

	if *list && *upload != "" {
		fmt.Println("错误：-list 和 -upload 不能同时使用")
		os.Exit(1)
	}

	if *list && *object != "" {
		fmt.Println("错误：-object 只能与 -upload 配合使用")
		os.Exit(1)
	}

	if *upload != "" && *prefix != "" {
		fmt.Println("错误：-prefix 只能与 -list 配合使用")
		os.Exit(1)
	}

	if *upload != "" && *limit != 100 {
		fmt.Println("错误：-limit 只能与 -list 配合使用")
		os.Exit(1)
	}

	// 读取环境变量
	bucket := os.Getenv("COS_BUCKET")
	region := os.Getenv("COS_REGION")
	secretID := os.Getenv("COS_SECRET_ID")
	secretKey := os.Getenv("COS_SECRET_KEY")

	// 初始化 COS
	client, err := newCOSClient(bucket, region, secretID, secretKey)
	if err != nil {
		fmt.Printf("初始化 COS 失败: %v\n", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Minute,
	)
	defer cancel()

	// 列表操作
	if *list {
		if err := listObjects(ctx, client, *prefix, *limit); err != nil {
			fmt.Printf("列出文件失败: %v\n", err)
			os.Exit(1)
		}
	}

	// 上传操作
	if *upload != "" {
		if err := uploadFile(ctx, client, *upload, *object); err != nil {
			fmt.Printf("上传文件失败: %v\n", err)
			os.Exit(1)
		}
	}
}

// 初始化 COS 客户端
func newCOSClient(
	bucket string,
	region string,
	secretID string,
	secretKey string,
) (*cos.Client, error) {

	endpoint := fmt.Sprintf(
		"https://%s.cos.%s.myqcloud.com",
		bucket,
		region,
	)

	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("COS Endpoint 无效: %w", err)
	}

	client := cos.NewClient(
		&cos.BaseURL{BucketURL: u},
		&http.Client{
			Timeout: 30 * time.Minute,
			Transport: &cos.AuthorizationTransport{
				SecretID:  secretID,
				SecretKey: secretKey,
			},
		},
	)

	return client, nil
}

// 列出 COS 对象
func listObjects(
	ctx context.Context,
	client *cos.Client,
	prefix string,
	limit int,
) error {

	fmt.Println("\n开始获取 COS 文件列表...")
	fmt.Printf("Prefix: %s\n", prefix)
	if limit > 0 {
		fmt.Printf("Limit: %d\n", limit)
	} else {
		fmt.Println("Limit: 不限制")
	}
	fmt.Println(strings.Repeat("-", 100))

	fmt.Printf(
		"%-65s %-15s %-20s\n",
		"Object",
		"Size",
		"LastModified",
	)

	fmt.Println(strings.Repeat("-", 100))

	var marker string
	var count int

	for {
		maxKeys := 1000
		if limit > 0 {
			remaining := limit - count
			if remaining <= 0 {
				break
			}
			if remaining < maxKeys {
				maxKeys = remaining
			}
		}

		opt := &cos.BucketGetOptions{
			Prefix:  prefix,
			Marker:  marker,
			MaxKeys: maxKeys,
		}

		result, _, err := client.Bucket.Get(ctx, opt)
		if err != nil {
			return fmt.Errorf("获取对象列表失败: %w", err)
		}

		for _, item := range result.Contents {
			if limit > 0 && count >= limit {
				break
			}

			count++

			fmt.Printf(
				"%-65s %-15s %-20s\n",
				item.Key,
				formatSize(item.Size),
				item.LastModified,
			)
		}

		if limit > 0 && count >= limit {
			break
		}

		if !result.IsTruncated {
			break
		}

		nextMarker := result.NextMarker

		if nextMarker == "" {
			if len(result.Contents) == 0 {
				return fmt.Errorf("COS 分页异常：没有下一页标记和对象")
			}
			nextMarker = result.Contents[len(result.Contents)-1].Key
		}

		if nextMarker == marker {
			return fmt.Errorf("COS 分页标记未变化: %s", marker)
		}

		marker = nextMarker
	}

	fmt.Println(strings.Repeat("-", 100))
	fmt.Printf("共找到 %d 个对象\n", count)

	return nil
}

// 上传文件
func uploadFile(
	ctx context.Context,
	client *cos.Client,
	filePath string,
	objectName string,
) error {

	info, err := os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("文件不存在或无法访问: %w", err)
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("指定路径不是普通文件: %s", filePath)
	}

	if objectName == "" {
		objectName = filepath.Base(filePath)
	}

	fmt.Println("\n开始上传 COS...")
	fmt.Printf("本地文件: %s\n", filePath)
	fmt.Printf("目标对象: %s\n", objectName)
	fmt.Printf("文件大小: %s\n", formatSize(info.Size()))

	start := time.Now()

	resp, err := client.Object.PutFromFile(
		ctx,
		objectName,
		filePath,
		nil,
	)
	if err != nil {
		return fmt.Errorf("上传失败: %w", err)
	}

	fmt.Println("\n上传成功!")
	fmt.Printf("Object: %s\n", objectName)
	fmt.Printf("ETag: %s\n", resp.Header.Get("ETag"))
	fmt.Printf("文件大小: %s\n", formatSize(info.Size()))
	fmt.Printf("耗时: %s\n", time.Since(start).Round(time.Millisecond))

	return nil
}

// 文件大小格式化
func formatSize(size int64) string {
	const unit = 1024

	if size < unit {
		return fmt.Sprintf("%d B", size)
	}

	div := int64(unit)
	exp := 0

	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}

	units := []string{"KB", "MB", "GB", "TB", "PB"}

	return fmt.Sprintf(
		"%.2f %s",
		float64(size)/float64(div),
		units[exp],
	)
}
