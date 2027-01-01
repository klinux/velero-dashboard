package session

import (
	"context"
	"encoding/json"
	"fmt"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
)

const (
	revocationConfigMapName = "velero-dashboard-sessions"
	revocationDataKey       = "revocations.json"
)

// K8sStore keeps the revocation list in a ConfigMap, so every replica sees
// logouts. It holds only session IDs, usernames and timestamps, no secrets.
type K8sStore struct {
	clientset kubernetes.Interface
	namespace string
	logger    *zap.Logger
}

func NewK8sStore(namespace string, logger *zap.Logger) (*K8sStore, error) {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to get in-cluster config: %w", err)
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes client: %w", err)
	}
	return newK8sStore(cs, namespace, logger), nil
}

func newK8sStore(cs kubernetes.Interface, namespace string, logger *zap.Logger) *K8sStore {
	return &K8sStore{clientset: cs, namespace: namespace, logger: logger}
}

func (s *K8sStore) Load(ctx context.Context) (State, error) {
	cm, err := s.clientset.CoreV1().ConfigMaps(s.namespace).Get(ctx, revocationConfigMapName, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	return decode(cm)
}

func decode(cm *corev1.ConfigMap) (State, error) {
	var st State
	if raw := cm.Data[revocationDataKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &st); err != nil {
			return State{}, fmt.Errorf("invalid revocation state: %w", err)
		}
	}
	return st, nil
}

// Update does a read-modify-write, retrying on conflicts so concurrent
// logouts on different replicas are not lost.
func (s *K8sStore) Update(ctx context.Context, mutate func(*State)) error {
	cms := s.clientset.CoreV1().ConfigMaps(s.namespace)
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		cm, err := cms.Get(ctx, revocationConfigMapName, metav1.GetOptions{})
		create := apierrors.IsNotFound(err)
		if err != nil && !create {
			return err
		}
		if create {
			cm = &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
				Name: revocationConfigMapName,
				Labels: map[string]string{
					"app.kubernetes.io/name":      "velero-dashboard",
					"app.kubernetes.io/component": "sessions",
				},
			}}
		}
		st, err := decode(cm)
		if err != nil {
			return err
		}
		st.ensureMaps()
		mutate(&st)
		raw, err := json.Marshal(st)
		if err != nil {
			return err
		}
		if cm.Data == nil {
			cm.Data = map[string]string{}
		}
		cm.Data[revocationDataKey] = string(raw)
		if create {
			_, err = cms.Create(ctx, cm, metav1.CreateOptions{})
			if apierrors.IsAlreadyExists(err) {
				// Created concurrently by another replica: retry as an update.
				return apierrors.NewConflict(corev1.Resource("configmaps"), revocationConfigMapName, err)
			}
			return err
		}
		_, err = cms.Update(ctx, cm, metav1.UpdateOptions{})
		return err
	})
}

func (s *K8sStore) Close() error { return nil }
