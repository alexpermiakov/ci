// cm2deploy: a tiny controller that turns a labelled ConfigMap into a Deployment.
//
//	ConfigMap (managed-by=cm2deploy, data.image, data.replicas)
//	        │  watched via For()
//	        ▼
//	  Reconcile(namespace/name)  ──creates/updates──▶  Deployment (same name, owned by the CM)
//	        ▲                                                 │
//	        └──────────── watched via Owns() ─────────────────┘
//
// Docs:
//   - Reconciler / Request / Result: https://pkg.go.dev/sigs.k8s.io/controller-runtime/pkg/reconcile
//   - client (Get/Create/Update/Patch): https://pkg.go.dev/sigs.k8s.io/controller-runtime/pkg/client
//   - builder (For/Owns/Watches/Complete): https://pkg.go.dev/sigs.k8s.io/controller-runtime/pkg/builder
//   - manager:                          https://pkg.go.dev/sigs.k8s.io/controller-runtime/pkg/manager
//   - Kubebuilder book (concepts):       https://book.kubebuilder.io/cronjob-tutorial/controller-overview
package main

import (
	"context"
	"fmt"
	"os"

	appsv1 "k8s.io/api/apps/v1"                         // Go structs for apps/v1 kinds (Deployment, StatefulSet, ...)
	corev1 "k8s.io/api/core/v1"                         // Go structs for core/v1 kinds (ConfigMap, Pod, ...)
	apierrors "k8s.io/apimachinery/pkg/api/errors"      // helpers to classify API errors: IsNotFound, IsConflict, ...
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"       // ObjectMeta, LabelSelector, OwnerReference — shared by all kinds
	"k8s.io/apimachinery/pkg/runtime"                   // Scheme: registry mapping Go types <-> GroupVersionKind
	"k8s.io/apimachinery/pkg/types"                     // NamespacedName, UID
	clientgoscheme "k8s.io/client-go/kubernetes/scheme" // AddToScheme for every built-in Kubernetes type
	ctrl "sigs.k8s.io/controller-runtime"               // convenience aliases: ctrl.Request, ctrl.Result, ctrl.NewManager, ...
	"sigs.k8s.io/controller-runtime/pkg/client"         // the generic client interface embedded below
	"sigs.k8s.io/controller-runtime/pkg/log/zap"        // zap-backed implementation of the logr interface
)

// ConfigMapReconciler holds the dependencies Reconcile needs.
//
// client.Client is *embedded* (no field name), so its methods are promoted:
// we can write r.Get / r.Create / r.Update instead of r.Client.Get.
// The client returned by the manager READS from a local informer cache
// (fast, no API round-trip) and WRITES directly to the API server.
type ConfigMapReconciler struct {
	client.Client
	Scheme *runtime.Scheme // kept so we can look up GVKs (e.g. for owner references)
}

// Reconcile is the one method required by the reconcile.Reconciler interface.
//
// It is LEVEL-triggered, not edge-triggered: req only carries namespace/name,
// NOT what happened (create/update/delete) or the object itself. So the job is
// always the same: "read current state, compare to desired state, fix the gap".
// It must be safe to call any number of times (idempotent).
//
// The controller calls this from a work queue. Duplicate events for the same
// key are collapsed, and the same key is never processed by two workers at once.
func (r *ConfigMapReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	// Logger pre-populated by controller-runtime with controller name,
	// the object's namespace/name and a unique reconcileID.
	log := ctrl.LoggerFrom(ctx)

	// Load the ConfigMap named in the request into cm.
	// We pass &cm (a pointer) so Get can fill the struct in place.
	// This read hits the informer cache, not the API server.
	var cm corev1.ConfigMap
	if err := r.Get(ctx, req.NamespacedName, &cm); err != nil {
		if apierrors.IsNotFound(err) {
			// Object was deleted between the event and now. Nothing to do:
			// the Deployment carries an OwnerReference to this ConfigMap, so the
			// Kubernetes garbage collector deletes it for us.
			return ctrl.Result{}, nil
		}
		// Any other error: returning it makes the controller requeue this
		// key with exponential backoff (rate-limited retry).
		return ctrl.Result{}, err
	}

	// Ignore ConfigMaps that aren't ours. Without this, the reconciler
	// fires for every ConfigMap in the cluster, including kube-system.
	// HINT: this filter runs *after* the event was queued. Look up
	// builder.WithPredicates / predicate.NewPredicateFuncs to filter earlier.
	if cm.Labels["managed-by"] != "cm2deploy" {
		return ctrl.Result{}, nil
	}

	// ---- Desired state, derived from the ConfigMap's data ----

	image := cm.Data["image"]
	if image == "" {
		return ctrl.Result{}, nil // not enough info to build a Deployment yet
	}

	// Default to 1 replica. int32(1) is a type conversion: a bare `1` would be
	// an `int`, but DeploymentSpec.Replicas is *int32, so we need an int32.
	// `var replicas int32 = 1` is exactly equivalent.
	replicas := int32(1)

	// ConfigMap data is always map[string]string, so "3" must be parsed.
	// Sscanf = "scan from String, using a Format": read v, match "%d"
	// (a decimal integer), store it into replicas (needs a pointer to write to).
	// It returns (itemsParsed, err); `_, _ =` explicitly throws both away.
	// HINT: on bad input ("abc") replicas silently stays 1, and "3abc" parses
	// as 3. Compare with strconv.ParseInt / strconv.Atoi and decide what you want.
	if v, ok := cm.Data["replicas"]; ok {
		_, _ = fmt.Sscanf(v, "%d", &replicas)
	}

	// ---- Actual state: does the Deployment already exist? ----

	var deploy appsv1.Deployment
	err := r.Get(ctx, types.NamespacedName{Namespace: cm.Namespace, Name: cm.Name}, &deploy)

	switch {
	case apierrors.IsNotFound(err):
		// Doesn't exist → build it from scratch and Create it.
		one := replicas // HINT: this copy isn't needed; &replicas would work too.
		deploy = appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{
				Name:      cm.Name,
				Namespace: cm.Namespace,
				Labels:    map[string]string{"managed-by": "cm2deploy"},
				// OwnerReference = "this Deployment belongs to that ConfigMap".
				// Used by (1) the garbage collector: delete CM → Deployment deleted,
				// and (2) Owns() in SetupWithManager to map Deployment events back
				// to the owning ConfigMap.
				// HINT: Owns() only follows owner refs with Controller: true.
				// Check what this ref sets, and look at
				// controllerutil.SetControllerReference.
				OwnerReferences: []metav1.OwnerReference{{
					APIVersion: "v1",
					Kind:       "ConfigMap",
					Name:       cm.Name,
					UID:        cm.UID,
				}},
			},
			Spec: appsv1.DeploymentSpec{
				// Pointer because nil means "not set, apply default" — distinct from 0.
				Replicas: &one,
				// Selector must match the pod template labels, and is immutable after create.
				Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": cm.Name}},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": cm.Name}},
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{Name: "app", Image: image}},
					},
				},
			},
		}
		if err := r.Create(ctx, &deploy); err != nil {
			return ctrl.Result{}, err // requeue with backoff
		}
		log.Info("created deployment", "name", deploy.Name)

	case err != nil:
		// Some real error reading the Deployment → retry with backoff.
		return ctrl.Result{}, err

	default:
		// Exists → compare actual vs desired and Update only the drift.
		//
		// IMPORTANT: only Update if something actually changed.
		// Otherwise: Update bumps resourceVersion → Deployment event fires
		// → Owns() maps it back to this ConfigMap → Reconcile runs again
		// → Update again → infinite loop, hammering the API server.
		//
		// HINT: only replicas is compared here. What happens if the user
		// changes data.image in the ConfigMap?
		if deploy.Spec.Replicas == nil || *deploy.Spec.Replicas != replicas {
			// deploy is just a local Go struct copied from the cache.
			// Changing it changes nothing in the cluster until we send it
			// with Update. Update can fail with a Conflict if someone else
			// changed the object since we read it — returning err retries.
			deploy.Spec.Replicas = &replicas
			if err := r.Update(ctx, &deploy); err != nil {
				return ctrl.Result{}, err
			}
		}
	}

	// Empty Result + nil error = "done, don't requeue; wait for the next event".
	// Other options: ctrl.Result{RequeueAfter: 30 * time.Second} to poll later.
	// If err != nil, the Result is ignored and backoff-requeue is used instead.
	return ctrl.Result{}, nil
}

// SetupWithManager wires this reconciler into the manager using the builder.
//
//   - For(&ConfigMap{}):   the PRIMARY resource. Watch all ConfigMaps; on any
//     event enqueue that ConfigMap's own namespace/name.
//     Also names the controller ("configmap") for logs/metrics.
//   - Owns(&Deployment{}): SECONDARY resource. Watch Deployments; on an event
//     look at its controller OwnerReference and, if the owner is a ConfigMap,
//     enqueue the OWNER's namespace/name (not the Deployment's). So if someone
//     scales/deletes the Deployment by hand, we reconcile it back.
//   - Complete(r):         build the controller, register it with the manager,
//     use r as the Reconciler. Nothing runs yet — that happens in mgr.Start.
func (r *ConfigMapReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&corev1.ConfigMap{}).
		Owns(&appsv1.Deployment{}).
		Complete(r)
}

func main() {
	// controller-runtime logs through logr (an interface). This plugs in zap
	// as the backend. DevMode = human-readable console output, debug level.
	ctrl.SetLogger(zap.New(zap.UseDevMode(true)))

	// ctrl.Log is the global root logger. WithName adds a label to every line
	// it prints ("setup	starting manager") so you can tell which part of the
	// program logged. "setup" is just a convention for startup code.
	setupLog := ctrl.Log.WithName("setup")

	// The Scheme maps Go types <-> Kubernetes GroupVersionKind, e.g.
	// *corev1.ConfigMap <-> v1/ConfigMap. The client needs it to know which
	// REST path to call and how to (de)serialize objects.
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme) // register all built-in types
	// No myv1.AddToScheme — no custom types to register.

	// GetConfigOrDie finds cluster credentials: --kubeconfig flag, $KUBECONFIG,
	// in-cluster ServiceAccount, then ~/.kube/config. Exits if none found.
	//
	// NewManager creates the shared pieces every controller uses:
	// informer cache, client, metrics endpoint, health probes, (optional)
	// leader election. It does not connect/watch anything yet.
	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{Scheme: scheme})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	// Build our reconciler with the manager's (cache-backed) client and
	// register it. One manager can host many controllers.
	if err = (&ConfigMapReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create controller")
		os.Exit(1)
	}

	// Start blocks until the context is cancelled. It:
	//   1. starts informers (LIST + WATCH ConfigMaps and Deployments),
	//   2. waits for the cache to sync,
	//   3. starts the controller workers that pull keys off the queue
	//      and call Reconcile.
	// SetupSignalHandler returns a context cancelled on SIGINT/SIGTERM
	// (Ctrl-C), giving a graceful shutdown. A second signal exits immediately.
	setupLog.Info("starting manager")
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
