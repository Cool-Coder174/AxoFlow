import { z } from 'zod';

export const StepRequestSchema = z.object({
  id: z.string().uuid(),
  goal: z.string(),
  repoContext: z.string(),
  stepTitle: z.string(),
  stepDescription: z.string(),
  prompt: z.string(),
});

export type StepRequest = z.infer<typeof StepRequestSchema>;

export const StepResponseSchema = z.object({
  id: z.string().uuid(),
  success: z.boolean(),
  output: z.string(),
  error: z.string().optional(),
  filesChanged: z.array(z.string()).optional(),
  duration_ms: z.number().optional(),
});

export type StepResponse = z.infer<typeof StepResponseSchema>;
