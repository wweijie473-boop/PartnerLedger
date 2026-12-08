package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const MaxUpload = 5 << 20

type Store struct {
	client *s3.Client
	bucket string
}

func NewStore(endpoint, bucket, access, secret string) *Store {
	if endpoint == "" || bucket == "" || access == "" || secret == "" {
		return nil
	}
	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(endpoint), Region: "us-east-1", UsePathStyle: true,
		Credentials:                credentials.NewStaticCredentialsProvider(access, secret, ""),
		HTTPClient:                 &http.Client{Timeout: 6 * time.Second},
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})
	return &Store{client: client, bucket: bucket}
}

func (s *Store) Put(ctx context.Context, key, kind string, body []byte) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), Body: bytes.NewReader(body),
		ContentType: aws.String(kind),
	})
	return err
}

func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	obj, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, 0, err
	}
	return obj.Body, aws.ToInt64(obj.ContentLength), nil
}

func (s *Store) Delete(ctx context.Context, key string) {
	_, _ = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
}

type Images struct {
	Full, Thumb []byte
	ContentType string
}

func Prepare(body []byte) (Images, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") ||
		config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 16_000_000 {
		return Images{}, errors.New("invalid image")
	}
	input, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return Images{}, err
	}
	transparent := false
	if opaque, ok := input.(interface{ Opaque() bool }); ok {
		transparent = !opaque.Opaque()
	}
	encode := func(limit int) ([]byte, error) {
		size := input.Bounds().Size()
		largest := max(size.X, size.Y)
		if largest > limit {
			size = image.Pt(max(1, size.X*limit/largest), max(1, size.Y*limit/largest))
		}
		resized := image.NewNRGBA(image.Rectangle{Max: size})
		draw.ApproxBiLinear.Scale(resized, resized.Bounds(), input, input.Bounds(), draw.Src, nil)
		var result bytes.Buffer
		var err error
		if transparent {
			err = png.Encode(&result, resized)
		} else {
			err = jpeg.Encode(&result, resized, &jpeg.Options{Quality: 80})
		}
		return result.Bytes(), err
	}
	kind := "image/jpeg"
	if transparent {
		kind = "image/png"
	}
	full, err := encode(1280)
	if err != nil {
		return Images{}, err
	}
	thumb, err := encode(360)
	return Images{Full: full, Thumb: thumb, ContentType: kind}, err
}
