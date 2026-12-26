import type { CampaignStatus } from '@/api/schema'

export const campaignStatusNames: Record<CampaignStatus, string> = {
  generating: 'Hazırlanıyor',
  ready: 'Taslak',
  queued: 'Alıcılar hazırlanıyor',
  sending: 'Gönderiliyor',
  completed: 'Tamamlandı',
  rejected: 'Reddedildi',
  failed: 'Başarısız',
}
