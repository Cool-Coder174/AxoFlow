import { z } from 'zod';

export const AdapterCapability = z.enum([
  'generate',
  'edit',
  'chat',
  'shell',
  'multi_file',
  'streaming',
]);

export type AdapterCapability = z.infer<typeof AdapterCapability>;

export const HealthStatus = z.enum(['ok', 'missing', 'error']);
export type HealthStatus = z.infer<typeof HealthStatus>;

export const HealthCheckResult = z.object({
  status: HealthStatus,
  version: z.string().optional(),
  detail: z.string().optional(),
});

export const AdapterSchema = z.object({
  name: z.string().min(1),
  displayName: z.string().min(1),
  capabilities: z.array(AdapterCapability),
  detect: z.function().returns(z.boolean()),
  healthcheck: z.function().returns(z.promise(HealthCheckResult)),
  buildPrompt: z.function()
    .args(z.string(), z.string(), z.string())
    .returns(z.string()),
  runPlanStep: z.function()
    .args(z.string())
    .returns(z.promise(z.object({
      success: z.boolean(),
      output: z.string(),
      error: z.string().optional(),
    }))),
});

export type Adapter = z.infer<typeof AdapterSchema>;
