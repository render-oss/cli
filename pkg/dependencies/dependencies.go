package dependencies

import (
	"sync"

	"github.com/render-oss/cli/pkg/analytics"
	"github.com/render-oss/cli/pkg/blueprint"
	"github.com/render-oss/cli/pkg/client"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/config"
	"github.com/render-oss/cli/pkg/deploy"
	"github.com/render-oss/cli/pkg/envgroup"
	"github.com/render-oss/cli/pkg/environment"
	"github.com/render-oss/cli/pkg/flowrun"
	"github.com/render-oss/cli/pkg/keyvalue"
	"github.com/render-oss/cli/pkg/logs"
	"github.com/render-oss/cli/pkg/owner"
	"github.com/render-oss/cli/pkg/postgres"
	"github.com/render-oss/cli/pkg/project"
	"github.com/render-oss/cli/pkg/registry"
	"github.com/render-oss/cli/pkg/resolve"
	"github.com/render-oss/cli/pkg/resource"
	"github.com/render-oss/cli/pkg/sandbox"
	"github.com/render-oss/cli/pkg/sandboxcredential"
	"github.com/render-oss/cli/pkg/sandboxgroup"
	"github.com/render-oss/cli/pkg/sandboximage"
	"github.com/render-oss/cli/pkg/sandboxsnapshot"
	"github.com/render-oss/cli/pkg/service"
	"github.com/render-oss/cli/pkg/sharedfilesystem"
	"github.com/render-oss/cli/pkg/tasks"
	"github.com/render-oss/cli/pkg/tui"
	"github.com/render-oss/cli/pkg/tui/views"
	workflowviews "github.com/render-oss/cli/pkg/tui/views/workflows"
	"github.com/render-oss/cli/pkg/user"
	"github.com/render-oss/cli/pkg/version"
	"github.com/render-oss/cli/pkg/workflow"
)

type cache[T any] struct {
	value T
	once  sync.Once
}

func (c *cache[T]) Get(fn func() T) T {
	c.once.Do(func() {
		c.value = fn()
	})
	return c.value
}

type cachedDependencies struct {
	envGroupRepo             cache[*envgroup.Repo]
	workflowLoader           cache[*workflowviews.WorkflowLoader]
	workflowService          cache[*workflow.Service]
	workflowRepo             cache[*workflow.Repo]
	workflowVersionRepo      cache[*version.Repo]
	taskRepo                 cache[*tasks.Repo]
	flowRunRepo              cache[*flowrun.Repo]
	projectRepo              cache[*project.Repo]
	environmentRepo          cache[*environment.Repo]
	serviceRepo              cache[*service.Repo]
	registryRepo             cache[*registry.Repo]
	registryService          cache[*registry.Service]
	postgresRepo             cache[*postgres.Repo]
	blueprintRepo            cache[*blueprint.Repo]
	blueprintService         cache[*blueprint.Service]
	sandboxRepo              cache[*sandbox.Repo]
	sandboxCredentialRepo    cache[*sandboxcredential.Repo]
	sandboxGroupRepo         cache[*sandboxgroup.Repo]
	sandboxSnapshotRepo      cache[*sandboxsnapshot.Repo]
	sandboxImageRepo         cache[*sandboximage.Repo]
	keyValueRepo             cache[*keyvalue.Repo]
	userRepo                 cache[*user.Repo]
	ownerRepo                cache[*owner.Repo]
	deployRepo               cache[*deploy.Repo]
	resolver                 cache[*resolve.Resolver]
	serviceService           cache[*service.Service]
	postgresService          cache[*postgres.Service]
	sandboxService           cache[*sandbox.Service]
	sandboxCredentialService cache[*sandboxcredential.Service]
	sandboxGroupService      cache[*sandboxgroup.Service]
	sandboxSnapshotService   cache[*sandboxsnapshot.Service]
	sandboxImageService      cache[*sandboximage.Service]
	keyValueService          cache[*keyvalue.Service]
	resourceService          cache[*resource.Service]
	logRepo                  cache[*logs.LogRepo]
	logLoader                cache[*views.LogLoader]
	resourceLoader           cache[*views.ResourceLoader]
	apiConfig                cache[*config.APIConfig]
	sharedFSService          cache[*sharedfilesystem.Service]
}

func (d *Dependencies) EnvGroupRepo() *envgroup.Repo {
	return d.cache.envGroupRepo.Get(func() *envgroup.Repo { return envgroup.NewRepo(d.client) })
}

type Dependencies struct {
	*Commands
	stack                *tui.StackModel
	client               *client.ClientWithResponses
	analytics            *analytics.Sender
	cache                *cachedDependencies
	DetectRuntimeSignals func() (command.RuntimeSignals, error)
}

func New(c *client.ClientWithResponses) *Dependencies {
	return &Dependencies{
		client:    c,
		analytics: analytics.New(c),
		Commands: &Commands{
			Workflow:  &WorkflowCommands{},
			Logs:      &LogsCommands{},
			Workspace: &WorkspaceCommands{},
			SSH:       &SSHCommands{},
		},
		cache:                &cachedDependencies{},
		DetectRuntimeSignals: command.DetectRuntimeSignals,
	}
}

// Analytics returns the process-wide CLI analytics sender.
func (d *Dependencies) Analytics() *analytics.Sender {
	return d.analytics
}

func (d *Dependencies) Stack() *tui.StackModel {
	return d.stack
}

func (d *Dependencies) SetStack(stack *tui.StackModel) {
	d.stack = stack
}

func (d *Dependencies) TaskRepo() *tasks.Repo {
	return d.cache.taskRepo.Get(func() *tasks.Repo {
		return tasks.NewRepo(d.client)
	})
}

func (d *Dependencies) FlowRunRepo() *flowrun.Repo {
	return d.cache.flowRunRepo.Get(func() *flowrun.Repo {
		return flowrun.NewRepo(d.client)
	})
}

func (d *Dependencies) WorkflowVersionRepo() *version.Repo {
	return d.cache.workflowVersionRepo.Get(func() *version.Repo {
		return version.NewRepo(d.client)
	})
}

func (d *Dependencies) WorkflowRepo() *workflow.Repo {
	return d.cache.workflowRepo.Get(func() *workflow.Repo {
		return workflow.NewRepo(d.client)
	})
}

func (d *Dependencies) ProjectRepo() *project.Repo {
	return d.cache.projectRepo.Get(func() *project.Repo {
		return project.NewRepo(d.client)
	})
}

func (d *Dependencies) EnvironmentRepo() *environment.Repo {
	return d.cache.environmentRepo.Get(func() *environment.Repo {
		return environment.NewRepo(d.client)
	})
}

func (d *Dependencies) ServiceRepo() *service.Repo {
	return d.cache.serviceRepo.Get(func() *service.Repo {
		return service.NewRepo(d.client)
	})
}

func (d *Dependencies) RegistryRepo() *registry.Repo {
	return d.cache.registryRepo.Get(func() *registry.Repo {
		return registry.NewRepo(d.client)
	})
}

func (d *Dependencies) PostgresRepo() *postgres.Repo {
	return d.cache.postgresRepo.Get(func() *postgres.Repo {
		return postgres.NewRepo(d.client)
	})
}

func (d *Dependencies) BlueprintRepo() *blueprint.Repo {
	return d.cache.blueprintRepo.Get(func() *blueprint.Repo {
		return blueprint.NewRepo(d.client)
	})
}

func (d *Dependencies) BlueprintService() *blueprint.Service {
	return d.cache.blueprintService.Get(func() *blueprint.Service {
		return blueprint.NewService(d.BlueprintRepo())
	})
}

func (d *Dependencies) SandboxRepo() *sandbox.Repo {
	return d.cache.sandboxRepo.Get(func() *sandbox.Repo {
		return sandbox.NewRepo(d.client)
	})
}

func (d *Dependencies) SandboxCredentialRepo() *sandboxcredential.Repo {
	return d.cache.sandboxCredentialRepo.Get(func() *sandboxcredential.Repo {
		return sandboxcredential.NewRepo(d.client)
	})
}

func (d *Dependencies) SandboxGroupRepo() *sandboxgroup.Repo {
	return d.cache.sandboxGroupRepo.Get(func() *sandboxgroup.Repo {
		return sandboxgroup.NewRepo(d.client)
	})
}

func (d *Dependencies) SandboxSnapshotRepo() *sandboxsnapshot.Repo {
	return d.cache.sandboxSnapshotRepo.Get(func() *sandboxsnapshot.Repo {
		return sandboxsnapshot.NewRepo(d.client)
	})
}

func (d *Dependencies) SandboxImageRepo() *sandboximage.Repo {
	return d.cache.sandboxImageRepo.Get(func() *sandboximage.Repo {
		return sandboximage.NewRepo(d.client)
	})
}

func (d *Dependencies) KeyValueRepo() *keyvalue.Repo {
	return d.cache.keyValueRepo.Get(func() *keyvalue.Repo {
		return keyvalue.NewRepo(d.client)
	})
}

func (d *Dependencies) UserRepo() *user.Repo {
	return d.cache.userRepo.Get(func() *user.Repo {
		return user.NewRepo(d.client)
	})
}

func (d *Dependencies) OwnerRepo() *owner.Repo {
	return d.cache.ownerRepo.Get(func() *owner.Repo {
		return owner.NewRepo(d.client)
	})
}

func (d *Dependencies) Resolver() *resolve.Resolver {
	return d.cache.resolver.Get(func() *resolve.Resolver {
		return resolve.New(d.OwnerRepo(), d.ProjectRepo(), d.EnvironmentRepo())
	})
}

func (d *Dependencies) DeployRepo() *deploy.Repo {
	return d.cache.deployRepo.Get(func() *deploy.Repo {
		return deploy.NewRepo(d.client)
	})
}

func (d *Dependencies) ServiceService() *service.Service {
	return d.cache.serviceService.Get(func() *service.Service {
		return service.NewService(d.ServiceRepo(), d.EnvironmentRepo(), d.ProjectRepo())
	})
}

func (d *Dependencies) PostgresService() *postgres.Service {
	return d.cache.postgresService.Get(func() *postgres.Service {
		return postgres.NewService(d.PostgresRepo(), d.EnvironmentRepo(), d.ProjectRepo(), d.Resolver())
	})
}

func (d *Dependencies) SandboxService() *sandbox.Service {
	return d.cache.sandboxService.Get(func() *sandbox.Service {
		return sandbox.NewService(d.SandboxRepo())
	})
}

func (d *Dependencies) SandboxCredentialService() *sandboxcredential.Service {
	return d.cache.sandboxCredentialService.Get(func() *sandboxcredential.Service {
		return sandboxcredential.NewService(d.SandboxCredentialRepo(), d.SandboxGroupService())
	})
}

func (d *Dependencies) SandboxGroupService() *sandboxgroup.Service {
	return d.cache.sandboxGroupService.Get(func() *sandboxgroup.Service {
		return sandboxgroup.NewService(d.SandboxGroupRepo(), d.Resolver())
	})
}

func (d *Dependencies) SharedFilesystemService() *sharedfilesystem.Service {
	return d.cache.sharedFSService.Get(func() *sharedfilesystem.Service {
		return sharedfilesystem.NewService(sharedfilesystem.NewRepo(d.client))
	})
}

func (d *Dependencies) SandboxSnapshotService() *sandboxsnapshot.Service {
	return d.cache.sandboxSnapshotService.Get(func() *sandboxsnapshot.Service {
		return sandboxsnapshot.NewService(d.SandboxSnapshotRepo(), d.SandboxGroupService())
	})
}

func (d *Dependencies) SandboxImageService() *sandboximage.Service {
	return d.cache.sandboxImageService.Get(func() *sandboximage.Service {
		return sandboximage.NewService(d.SandboxImageRepo(), d.SandboxGroupService())
	})
}

func (d *Dependencies) KeyValueService() *keyvalue.Service {
	return d.cache.keyValueService.Get(func() *keyvalue.Service {
		return keyvalue.NewService(d.KeyValueRepo(), d.EnvironmentRepo(), d.ProjectRepo(), d.Resolver())
	})
}

func (d *Dependencies) RegistryService() *registry.Service {
	return d.cache.registryService.Get(func() *registry.Service {
		return registry.NewService(d.RegistryRepo())
	})
}

func (d *Dependencies) ResourceService() *resource.Service {
	return d.cache.resourceService.Get(func() *resource.Service {
		return resource.NewResourceService(
			d.ServiceService(),
			d.PostgresService(),
			d.KeyValueService(),
			d.EnvironmentRepo(),
			d.ProjectRepo(),
			d.WorkflowService(),
		)
	})
}

func (d *Dependencies) WorkflowLoader() *workflowviews.WorkflowLoader {
	return d.cache.workflowLoader.Get(func() *workflowviews.WorkflowLoader {
		return workflowviews.NewWorkflowLoader(d.TaskRepo(), d.FlowRunRepo(), d.WorkflowService(), d.WorkflowVersionRepo(), d.WorkflowRepo())
	})
}

func (d *Dependencies) WorkflowService() *workflow.Service {
	return d.cache.workflowService.Get(func() *workflow.Service {
		return workflow.NewService(d.WorkflowRepo(), d.EnvironmentRepo(), d.ProjectRepo())
	})
}

func (d *Dependencies) APIConfig() *config.APIConfig {
	return d.cache.apiConfig.Get(func() *config.APIConfig {
		cfg, err := config.DefaultAPIConfig()
		if err != nil {
			panic(err)
		}
		return &cfg
	})
}

func (d *Dependencies) LogRepo() *logs.LogRepo {
	return d.cache.logRepo.Get(func() *logs.LogRepo {
		return logs.NewLogRepo(d.client, d.APIConfig())
	})
}

func (d *Dependencies) LogLoader() *views.LogLoader {
	return d.cache.logLoader.Get(func() *views.LogLoader {
		return views.NewLogLoader(d.LogRepo(), d.ServiceRepo(), d.KeyValueRepo(), d.PostgresRepo(), d.WorkflowRepo())
	})
}

func (d *Dependencies) ResourceLoader() *views.ResourceLoader {
	return d.cache.resourceLoader.Get(func() *views.ResourceLoader {
		return views.NewResourceLoader(d.ResourceService())
	})
}
