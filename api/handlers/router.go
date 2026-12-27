package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/datapointchris/goapiauth"
	"github.com/jackc/pgx/v5/pgxpool"

	"meso/api/models"
	"meso/api/repository"
)

// AdminGroup is the identity provider's group that operates the app.
const AdminGroup = "admin"

func admin(h http.HandlerFunc) http.HandlerFunc {
	return goapiauth.RequireGroup(AdminGroup, h).ServeHTTP
}

// adminOrService also passes a service client, which holds no group.
// goapiauth.LimitServices has already refused one whose scopes do not list the
// route in ServiceRoutes, so this lets through only a listed route.
func adminOrService(h http.HandlerFunc) http.HandlerFunc {
	forPeople := admin(h)
	return func(w http.ResponseWriter, r *http.Request) {
		if identity, _ := goapiauth.IdentityFrom(r.Context()); identity.Service {
			h(w, r)
			return
		}
		forPeople(w, r)
	}
}

// ServiceRoutes is every route a service client reaches, by the scope that
// reaches it, written as NewRouter registers them. A service client is refused
// with 403 everywhere else.
var ServiceRoutes = map[string][]string{
	// What `meso cycles list` and `show` read.
	"meso.cycles.read": {"GET /api/v1/cycles", "GET /api/v1/cycles/{id}"},
	// What `meso review` reads.
	"meso.review.read": {"GET /api/v1/review"},
	// What `meso admin feedback list` reads.
	"meso.feedback.read": {"GET /api/v1/feedback"},
}

// route is one method on one path, the handler answering it, and the types it
// reads and answers.
type route struct {
	method, path string
	handle       http.HandlerFunc
	types        *routeTypes
}

// NewRouter wires repositories → handlers → routes and returns the API mux. main()
// serves it in production and the handler tests build it against a throwaway
// Postgres, so the two can never drift — a route added to routeTable is exercised by
// both.
//
// A path under /api/v1/ that no route matches is a 404, and a method no route on
// its path takes is a 405 naming the methods it does take.
//
// metadata serves the RFC 9728 document. main passes nil while PUBLIC_URL is
// unset, because only the deployment knows the address it is reached at, and
// the route is then absent.
func NewRouter(pool *pgxpool.Pool, metadata http.Handler) *http.ServeMux {
	mux := http.NewServeMux()

	// Unauthenticated (auth middleware exempts the path): a CLI reads it before
	// it holds a token.
	if metadata != nil {
		mux.Handle("GET "+goapiauth.ProtectedResourcePath, metadata)
	}

	// Health — unauthenticated (auth middleware exempts /health).
	// Returns 503 on DB failure so docker/k8s healthchecks detect outages.
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := pool.Ping(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "error", "reason": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	allowed := make(map[string][]string)
	for _, rt := range routeTable(pool) {
		pattern := rt.method + " " + rt.path
		mux.HandleFunc(pattern, withRouteSpan(pattern, rt.handle))
		allowed[rt.path] = append(allowed[rt.path], rt.method)
	}
	for path, methods := range allowed {
		mux.HandleFunc(path, withRouteSpan(path, methodNotAllowed(methods)))
	}
	mux.HandleFunc("/api/v1/", withRouteSpan("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		writeNotFound(w, fmt.Sprintf("no route answers %s", r.URL.Path))
	}))

	return mux
}

// routeTable is every route under /api/v1/, each beside the types it reads and
// answers. NewRouter serves it, and openapi.json is reflected from its types.
func routeTable(pool *pgxpool.Pool) []route {
	movementRepo := repository.NewMovementRepo(pool)
	movementH := NewMovementHandler(movementRepo)
	workoutRepo := repository.NewWorkoutRepo(pool)
	workoutH := NewWorkoutHandler(workoutRepo)
	sessionRepo := repository.NewSessionRepo(pool)
	sessionH := NewSessionHandler(sessionRepo, workoutRepo)
	measurementRepo := repository.NewMeasurementRepo(pool)
	measurementH := NewMeasurementHandler(measurementRepo)
	statsH := NewStatsHandler(repository.NewStatsRepo(pool))
	logRepo := repository.NewLogRepo(pool)
	logH := NewLogHandler(logRepo)
	cycleRepo := repository.NewCycleRepo(pool)
	cycleH := NewCycleHandler(cycleRepo)
	feedbackH := NewFeedbackHandler(repository.NewFeedbackRepo(pool))
	reviewH := NewReviewHandler(
		repository.NewReviewRepo(sessionRepo, measurementRepo, logRepo, cycleRepo))

	return []route{
		{http.MethodGet, "/api/v1/{$}", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"message": "meso API"})
		}, answering[map[string]string]("describeAPI", "Name the API")},

		// Movements — the unified exercise/stretch/pose library.
		{
			http.MethodGet, "/api/v1/movements", movementH.List,
			answering[[]models.Movement]("listMovements", "List the movements the query keeps, by name").
				reading(reflect.TypeFor[MovementsQuery]()),
		},
		{
			http.MethodPost, "/api/v1/movements", movementH.Create,
			creating[models.Movement]("createMovement", "Create a movement").
				taking(reflect.TypeFor[models.MovementCreate]()),
		},
		{
			http.MethodGet, "/api/v1/movements/{id}", movementH.Get,
			answering[models.Movement]("readMovement", "Read one movement with its muscles and related movements"),
		},
		{
			http.MethodPut, "/api/v1/movements/{id}", movementH.Update,
			answering[models.Movement]("updateMovement", "Change the fields the body names on one movement").
				taking(reflect.TypeFor[models.MovementUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/movements/{id}", movementH.Delete,
			answeringNothing("deleteMovement", "Delete a movement that nothing references"),
		},

		// Movement relationships — the self-ref alternate/antagonist join.
		{
			http.MethodPost, "/api/v1/movements/{id}/related", movementH.AddRelated,
			answering[models.Movement]("addRelatedMovement", "Relate another movement to this one, and read this one back").
				taking(reflect.TypeFor[models.RelationshipInput]()),
		},
		{
			http.MethodDelete, "/api/v1/movements/{id}/related/{rid}", movementH.RemoveRelated,
			answering[models.Movement]("removeRelatedMovement", "Drop this movement's relationships to another, and read this one back").
				reading(reflect.TypeFor[RelatedQuery]()),
		},

		// Muscle lookup — the tagging vocabulary the UI offers.
		{
			http.MethodGet, "/api/v1/muscles", movementH.ListMuscles,
			answering[[]models.Muscle]("listMuscles", "List the muscles a movement may be tagged with"),
		},

		// Workouts — ordered, themed compositions of movements.
		{
			http.MethodGet, "/api/v1/workouts", workoutH.List,
			answering[[]models.Workout]("listWorkouts", "List the workouts the query keeps, by name").
				reading(reflect.TypeFor[WorkoutsQuery]()),
		},
		{
			http.MethodPost, "/api/v1/workouts", workoutH.Create,
			creating[models.Workout]("createWorkout", "Create a workout, with its movements where the body names them").
				taking(reflect.TypeFor[models.WorkoutCreate]()),
		},
		{
			http.MethodGet, "/api/v1/workouts/{id}", workoutH.Get,
			answering[models.Workout]("readWorkout", "Read one workout with its movements in order"),
		},
		{
			http.MethodPut, "/api/v1/workouts/{id}", workoutH.Update,
			answering[models.Workout]("updateWorkout", "Change the fields the body names on one workout").
				taking(reflect.TypeFor[models.WorkoutUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/workouts/{id}", workoutH.Delete,
			answeringNothing("deleteWorkout", "Delete a workout that no cycle holds"),
		},

		// Workout composition — the ordered movement list. PATCH without an entry id
		// reorders; PATCH with one edits/swaps that entry.
		{
			http.MethodPost, "/api/v1/workouts/{id}/movements", workoutH.AddMovement,
			answering[models.Workout]("addWorkoutMovement", "Append a movement to a workout, and read the workout back").
				taking(reflect.TypeFor[models.WorkoutMovementInput]()),
		},
		{
			http.MethodPatch, "/api/v1/workouts/{id}/movements", workoutH.ReorderMovements,
			answering[models.Workout]("reorderWorkoutMovements", "Put a workout's movements in the order the body names").
				taking(reflect.TypeFor[models.WorkoutMovementOrder]()),
		},
		{
			http.MethodPatch, "/api/v1/workouts/{id}/movements/{entryID}", workoutH.UpdateMovement,
			answering[models.Workout]("updateWorkoutMovement", "Change or swap one movement of a workout").
				taking(reflect.TypeFor[models.WorkoutMovementUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/workouts/{id}/movements/{entryID}", workoutH.RemoveMovement,
			answering[models.Workout]("removeWorkoutMovement", "Remove one movement from a workout, and read the workout back"),
		},

		// Sessions — workouts performed on a date, the logged instance.
		// POST with a workout_id copies that template's movements in as targets; without one
		// the session starts empty and grows through the sub-resource POST as the workout is
		// performed. The entry PATCH overrides done / edits this session's target / swaps an
		// entry mid-session; POST .../workout promotes what was performed free-form into a
		// reusable template; POST .../finish ends it.
		{
			http.MethodGet, "/api/v1/sessions", sessionH.List,
			answering[[]models.WorkoutSession]("listSessions", "List the sessions the query keeps, newest first").
				reading(reflect.TypeFor[SessionsQuery]()),
		},
		{
			http.MethodPost, "/api/v1/sessions", sessionH.Create,
			creating[models.WorkoutSession]("createSession", "Start a session, from a workout where the body names one").
				taking(reflect.TypeFor[models.WorkoutSessionCreate]()),
		},
		{
			http.MethodGet, "/api/v1/sessions/{id}", sessionH.Get,
			answering[models.WorkoutSession]("readSession", "Read one session with its movements and sets"),
		},
		{
			http.MethodPut, "/api/v1/sessions/{id}", sessionH.Update,
			answering[models.WorkoutSession]("updateSession", "Change the fields the body names on one session").
				taking(reflect.TypeFor[models.WorkoutSessionUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/sessions/{id}", sessionH.Delete,
			answeringNothing("deleteSession", "Delete a session with everything logged in it"),
		},
		{
			http.MethodPost, "/api/v1/sessions/{id}/finish", sessionH.Finish,
			answering[models.WorkoutSession]("finishSession", "End a session, which a second call leaves ended"),
		},
		{
			http.MethodPost, "/api/v1/sessions/{id}/movements", sessionH.AddMovement,
			creating[models.WorkoutSession]("addSessionMovement", "Append a movement to a session, and read the session back").
				taking(reflect.TypeFor[models.SessionMovementInput]()),
		},
		{
			http.MethodPatch, "/api/v1/sessions/{id}/movements/{entryID}", sessionH.UpdateMovement,
			answering[models.WorkoutSession]("updateSessionMovement", "Change, mark done or swap one movement of a session").
				taking(reflect.TypeFor[models.SessionMovementUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/sessions/{id}/movements/{entryID}", sessionH.RemoveMovement,
			answering[models.WorkoutSession]("removeSessionMovement", "Remove one movement and its sets from a session"),
		},
		{
			http.MethodPost, "/api/v1/sessions/{id}/workout", sessionH.Promote,
			creating[models.Workout]("promoteSession", "Make a workout from what a session performed").
				taking(reflect.TypeFor[models.SessionPromote]()),
		},

		// Sets — what was actually performed, one row per set. The POST is the most-tapped
		// write in the app: an empty body repeats the last set, so logging one costs a tap.
		{
			http.MethodPost, "/api/v1/sessions/{id}/movements/{entryID}/sets", sessionH.AddSet,
			creating[models.WorkoutSession]("addSessionSet", "Log one set, where an empty object repeats the last one").
				taking(reflect.TypeFor[models.SessionSetInput]()),
		},
		{
			http.MethodPatch, "/api/v1/sessions/{id}/movements/{entryID}/sets/{setID}", sessionH.UpdateSet,
			answering[models.WorkoutSession]("updateSessionSet", "Correct one logged set").
				taking(reflect.TypeFor[models.SessionSetUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/sessions/{id}/movements/{entryID}/sets/{setID}", sessionH.RemoveSet,
			answering[models.WorkoutSession]("removeSessionSet", "Remove one logged set"),
		},

		// Metrics + measurements — the tracked stats time series. Metrics are
		// the definition vocabulary; measurements are dated readings against them; the
		// {name}/trend sub-resource returns one metric's series plus its summary numbers.
		{
			http.MethodGet, "/api/v1/metrics", measurementH.ListMetrics,
			answering[[]models.MetricDefinition]("listMetrics", "List every defined metric"),
		},
		{
			http.MethodPost, "/api/v1/metrics", measurementH.DefineMetric,
			creating[models.MetricDefinition]("defineMetric", "Define a metric").
				taking(reflect.TypeFor[models.MetricDefinitionCreate]()),
		},
		{
			http.MethodGet, "/api/v1/metrics/{name}", measurementH.GetMetric,
			answering[models.MetricDefinition]("readMetric", "Read one metric's definition"),
		},
		{
			http.MethodPut, "/api/v1/metrics/{name}", measurementH.UpdateMetric,
			answering[models.MetricDefinition]("updateMetric", "Change the fields the body names on one metric").
				taking(reflect.TypeFor[models.MetricDefinitionUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/metrics/{name}", measurementH.DeleteMetric,
			answeringNothing("deleteMetric", "Delete a metric that no reading references"),
		},
		{
			http.MethodGet, "/api/v1/metrics/{name}/trend", measurementH.Trend,
			answering[models.MetricTrend]("readMetricTrend", "Read one metric's readings in the window, with their summary").
				reading(reflect.TypeFor[WindowQuery]()),
		},
		{
			http.MethodGet, "/api/v1/measurements", measurementH.List,
			answering[[]models.Measurement]("listMeasurements", "List the readings the query keeps, newest first").
				reading(reflect.TypeFor[MeasurementsQuery]()),
		},
		{
			http.MethodPost, "/api/v1/measurements", measurementH.Record,
			creating[models.Measurement]("recordMeasurement", "Record one reading of a metric").
				taking(reflect.TypeFor[models.MeasurementCreate]()),
		},
		{
			http.MethodGet, "/api/v1/measurements/{id}", measurementH.Get,
			answering[models.Measurement]("readMeasurement", "Read one reading"),
		},
		{
			http.MethodPut, "/api/v1/measurements/{id}", measurementH.Update,
			answering[models.Measurement]("updateMeasurement", "Change the fields the body names on one reading").
				taking(reflect.TypeFor[models.MeasurementUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/measurements/{id}", measurementH.Delete,
			answeringNothing("deleteMeasurement", "Delete one reading"),
		},

		// Stats — the aggregated stats-page payload in one read.
		{
			http.MethodGet, "/api/v1/stats", statsH.Summary,
			answering[models.StatsSummary]("readStats", "Read every metric's trend with the library and session summaries"),
		},

		// Fitness log — the dated training journal, `meso review`'s substrate.
		{
			http.MethodGet, "/api/v1/log", logH.List,
			answering[[]models.FitnessLogEntry]("listLogEntries", "List the journal entries the query keeps, newest first").
				reading(reflect.TypeFor[LogQuery]()),
		},
		{
			http.MethodPost, "/api/v1/log", logH.Create,
			creating[models.FitnessLogEntry]("createLogEntry", "Write a journal entry").
				taking(reflect.TypeFor[models.FitnessLogEntryCreate]()),
		},
		{
			http.MethodGet, "/api/v1/log/{id}", logH.Get,
			answering[models.FitnessLogEntry]("readLogEntry", "Read one journal entry"),
		},
		{
			http.MethodPut, "/api/v1/log/{id}", logH.Update,
			answering[models.FitnessLogEntry]("updateLogEntry", "Change the fields the body names on one journal entry").
				taking(reflect.TypeFor[models.FitnessLogEntryUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/log/{id}", logH.Delete,
			answeringNothing("deleteLogEntry", "Delete one journal entry"),
		},

		// Cycles — mesocycles: ordered sequences of workouts toward a goal.
		// The sub-resource PATCH without an entry id reorders; with one it edits/swaps.
		{
			http.MethodGet, "/api/v1/cycles", cycleH.List,
			answering[[]models.Cycle]("listCycles", "List the cycles the query keeps, by status, then name").
				reading(reflect.TypeFor[CyclesQuery]()),
		},
		{
			http.MethodPost, "/api/v1/cycles", cycleH.Create,
			creating[models.Cycle]("createCycle", "Create a cycle, with its workouts where the body names them").
				taking(reflect.TypeFor[models.CycleCreate]()),
		},
		{
			http.MethodGet, "/api/v1/cycles/{id}", cycleH.Get,
			answering[models.Cycle]("readCycle", "Read one cycle with its workouts in order"),
		},
		{
			http.MethodPut, "/api/v1/cycles/{id}", cycleH.Update,
			answering[models.Cycle]("updateCycle", "Change the fields the body names on one cycle").
				taking(reflect.TypeFor[models.CycleUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/cycles/{id}", cycleH.Delete,
			answeringNothing("deleteCycle", "Delete a cycle and its sequence"),
		},
		{
			http.MethodPost, "/api/v1/cycles/{id}/workouts", cycleH.AddWorkout,
			answering[models.Cycle]("addCycleWorkout", "Append a workout to a cycle, and read the cycle back").
				taking(reflect.TypeFor[models.CycleWorkoutInput]()),
		},
		{
			http.MethodPatch, "/api/v1/cycles/{id}/workouts", cycleH.ReorderWorkouts,
			answering[models.Cycle]("reorderCycleWorkouts", "Put a cycle's workouts in the order the body names").
				taking(reflect.TypeFor[models.CycleWorkoutOrder]()),
		},
		{
			http.MethodPatch, "/api/v1/cycles/{id}/workouts/{entryID}", cycleH.UpdateWorkout,
			answering[models.Cycle]("updateCycleWorkout", "Change or swap one workout of a cycle").
				taking(reflect.TypeFor[models.CycleWorkoutUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/cycles/{id}/workouts/{entryID}", cycleH.RemoveWorkout,
			answering[models.Cycle]("removeCycleWorkout", "Remove one workout from a cycle, and read the cycle back"),
		},

		// Feedback — in-app capture of papercuts and ideas about meso itself. The only
		// non-training resource here: the web app POSTs, and the reads/writes below serve
		// the CLI's `meso admin feedback` namespace. meso owns this data outright and
		// forwards it nowhere — whoever wants it reads it back out. Any signed-in user
		// captures, and only the admin group reads, edits or deletes. A service client
		// holding meso.feedback.read lists it as well.
		{
			http.MethodGet, "/api/v1/feedback", adminOrService(feedbackH.List),
			answering[[]models.Feedback]("listFeedback", "List the feedback the query keeps, newest first, for the admin group").
				reading(reflect.TypeFor[FeedbackQuery]()),
		},
		{
			http.MethodPost, "/api/v1/feedback", feedbackH.Create,
			creating[models.Feedback]("createFeedback", "Capture feedback about meso").
				taking(reflect.TypeFor[models.FeedbackCreate]()),
		},
		{
			http.MethodGet, "/api/v1/feedback/{id}", admin(feedbackH.Get),
			answering[models.Feedback]("readFeedback", "Read one piece of feedback, for the admin group"),
		},
		{
			http.MethodPut, "/api/v1/feedback/{id}", admin(feedbackH.Update),
			answering[models.Feedback]("updateFeedback", "Change the fields the body names on one piece of feedback, for the admin group").
				taking(reflect.TypeFor[models.FeedbackUpdate]()),
		},
		{
			http.MethodDelete, "/api/v1/feedback/{id}", admin(feedbackH.Delete),
			answeringNothing("deleteFeedback", "Delete one piece of feedback, for the admin group"),
		},

		// Review — active cycles + recent sessions/measurements/log in one payload, so
		// the next cycle can be drafted from real history.
		{
			http.MethodGet, "/api/v1/review", reviewH.Review,
			answering[models.Review]("readReview", "Read the active cycles and the window's sessions, readings and journal").
				reading(reflect.TypeFor[WindowQuery]()),
		},
	}
}

func methodNotAllowed(methods []string) http.HandlerFunc {
	allow := slices.Clone(methods)
	if slices.Contains(allow, http.MethodGet) {
		allow = append(allow, http.MethodHead)
	}
	slices.Sort(allow)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", strings.Join(allow, ", "))
		writeError(w, http.StatusMethodNotAllowed, fmt.Sprintf("%s takes %s, not %s", r.URL.Path, strings.Join(allow, ", "), r.Method))
	}
}
