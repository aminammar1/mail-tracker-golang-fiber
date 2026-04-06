package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"mailtruck/internal/config"
	"mailtruck/internal/model"
)

var ErrMessageNotFound = errors.New("message not found")

type MongoStore struct {
	client     *mongo.Client
	collection *mongo.Collection
}

func NewMongoStore(cfg config.Config) (*MongoStore, error) {
	if cfg.MongoURI == "" {
		return nil, errors.New("MONGODB_URI is required")
	}

	serverAPI := options.ServerAPI(options.ServerAPIVersion1)
	clientOptions := options.Client().
		ApplyURI(cfg.MongoURI).
		SetServerAPIOptions(serverAPI)

	client, err := mongo.Connect(clientOptions)
	if err != nil {
		return nil, fmt.Errorf("connect to mongodb: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var pingResult bson.M
	if err := client.Database("admin").RunCommand(ctx, bson.D{{Key: "ping", Value: 1}}).Decode(&pingResult); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("ping mongodb: %w", err)
	}

	return &MongoStore{
		client:     client,
		collection: client.Database(cfg.MongoDatabase).Collection(cfg.MongoCollection),
	}, nil
}

func (s *MongoStore) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return s.client.Disconnect(ctx)
}

func (s *MongoStore) SaveMessage(message model.Message) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := s.collection.InsertOne(ctx, cloneMessage(message))
	return err
}

func (s *MongoStore) UpdateMessage(message model.Message) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result, err := s.collection.ReplaceOne(ctx, bson.D{{Key: "_id", Value: message.ID}}, cloneMessage(message))
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return ErrMessageNotFound
	}

	return nil
}

func (s *MongoStore) GetMessage(id string) (model.Message, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var message model.Message
	err := s.collection.FindOne(ctx, bson.D{{Key: "_id", Value: id}}).Decode(&message)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return model.Message{}, ErrMessageNotFound
	}
	if err != nil {
		return model.Message{}, err
	}

	return cloneMessage(message), nil
}

func (s *MongoStore) ListMessages() []model.Message {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cursor, err := s.collection.Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}))
	if err != nil {
		return []model.Message{}
	}
	defer cursor.Close(ctx)

	var messages []model.Message
	if err := cursor.All(ctx, &messages); err != nil {
		return []model.Message{}
	}

	cloned := make([]model.Message, 0, len(messages))
	for _, message := range messages {
		cloned = append(cloned, cloneMessage(message))
	}

	return cloned
}

func cloneMessage(message model.Message) model.Message {
	cloned := message
	cloned.Recipients = make([]model.Recipient, len(message.Recipients))
	for index, recipient := range message.Recipients {
		clonedRecipient := recipient
		clonedRecipient.OpenEvents = append([]model.OpenEvent(nil), recipient.OpenEvents...)
		cloned.Recipients[index] = clonedRecipient
	}

	return cloned
}
