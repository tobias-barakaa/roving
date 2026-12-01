
import { api } from "./client";
import { endpoints } from "./endpoints";

export type AIProviderName = "openai" | "huggingface";

export interface AIProviderStatus {
  provider: AIProviderName;
  keyHint: string;
  createdAt: string;
  updatedAt: string;
}

export interface AIModel {
  id: string;
  name: string;
}

export interface AIPreference {
  provider: AIProviderName | null;
  model: string | null;
  updatedAt?: string;
}

export interface AIChatResponse {
  provider: AIProviderName;
  model: string;
  content: string;
  inputTokens: number;
  outputTokens: number;
}

export const aiApi = {
  async listProviders() {
    return api.get<{ providers: AIProviderStatus[] }>(
      endpoints.ai.providers,
    );
  },

  async saveProvider(provider: AIProviderName, apiKey: string) {
    return api.put<void>(endpoints.ai.provider(provider), { apiKey });
  },

  async deleteProvider(provider: AIProviderName) {
    return api.delete<void>(endpoints.ai.provider(provider));
  },

  async verifyProvider(provider: AIProviderName) {
    return api.post<void>(endpoints.ai.verify(provider));
  },

  async listModels(provider: AIProviderName) {
    return api.get<{ models: AIModel[] }>(
      endpoints.ai.models(provider),
    );
  },

  async getPreference() {
    return api.get<AIPreference>(endpoints.ai.preferences);
  },

  async savePreference(provider: AIProviderName, model: string) {
    return api.put<void>(endpoints.ai.preferences, {
      provider,
      model,
    });
  },

  async chat(message: string) {
    return api.post<AIChatResponse>(
      endpoints.ai.chat,
      { message },
    );
  },
};
