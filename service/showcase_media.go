package service

import (
	"context"
	"io"

	"github.com/CrowWizard/canvas/model"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/gabriel-vasile/mimetype"
)

// Inspect the independent copy, not the still-writable upload source. A forged
// upload Content-Type must never turn HTML/SVG/document bytes into public media.
func validateShowcaseCopyBytes(ctx context.Context, client *s3.Client, object model.StorageObject) error {
	result, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket:aws.String(object.Bucket), Key:aws.String(object.ObjectKey), Range:aws.String("bytes=0-4095")})
	if err != nil { return err }
	defer result.Body.Close()
	prefix, err := io.ReadAll(io.LimitReader(result.Body, 4096))
	if err != nil { return err }
	detected := mimetype.Detect(prefix).String()
	if !showcaseMIMEKind(detected, "") { return showcaseInputError("媒体实际内容不是受支持的安全图片、音频或视频，请重新导出并上传；修改文件扩展名或 MIME 类型无效") }
	for _, kind := range []string{"image", "audio", "video"} {
		if showcaseMIMEKind(object.MimeType, kind) != showcaseMIMEKind(detected, kind) { return showcaseInputError("媒体实际内容与登记类型不一致，请重新上传正确的文件") }
	}
	return nil
}
