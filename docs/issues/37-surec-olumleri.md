# 37: Süreç ölümleri ve ölüm anı

Status: done

**Kaynak:** D63, D64, D65; spec §14 (`worker`'ın ölüm anı); [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

Koşu `worker`, `api`, Valkey ve Postgres'i gerçekten öldürür. `worker` seçilen anda, işi yaparken ölür.

## Önce bitmesi gerekenler

- [32](32-docker-kapisi.md)
- [33](33-provider-ariza-plani.md)
- [35](35-sozlerin-denetimi.md)

## Dikkat

- Uygulama koduna dal girmez; `worker` dışarıdan bekletilir.
- 1. an için iş, kilitten sonra başlamış olmalıdır; yoksa önceki turun kaydı vurulabilir.
- Provider bekletmesi istemcinin 10 saniyesinden kısadır; yetişilemezse sonuç "denenmedi"dir.

## Kabul kriterleri

- [x] Dört an ve "iptal sürerken" ayrı ayrı yakalanır, spec'teki izleriyle kanıtlanır
- [x] 1. anda provider'a sorulmadan yeniden gönderilir; 2. anda sorulur, bulunamaz, gönderilir; 3. anda bulunur, gönderilmez; 4. anda Valkey'den anlaşılır
- [x] Anı kaçıran koşu "denenmedi" olur ve nedenini yazar
- [x] `worker` ölümü: iki kanal da en geç 2,5 dakikada sürer, yarım batch kaybolmaz ve yinelenmez
- [x] 2 `worker` seçilince ikincisi River lideridir; liderin öldüğü kanıtta yazar
- [x] `api` ölümü: gönderim durmaz, kaçan webhook'ların sonucu bulunur
- [x] Valkey ölümü: gönderim durmaz
- [x] Postgres ölümü: dönünce en geç 2,5 dakikada gönderim sürer; `runner` o sırada koşuyu sürdürür
- [x] İptal: yoldaki istek dışında yeni mesaj gitmez, bekleyenler `skipped` olur
- [x] "Yapılacak" yazılıp ölen `runner`, süreç ölümünü ikinci kez vermez; Docker'daki son ölüm saatine bakar
- [x] Docker'a erişim yoksa süreç ölümü seçilemez, neden bildirilir

## Sonuç (29 Aralık 2026)

| Gerçek koşu | Süre | Son ölümden sonra gönderimin sürmesi |
|---|---|---|
| Email, 1. an (seçildi) | 145 sn | 25,2 sn |
| SMS, 2. an (yolda) | 133 sn | 18,0 sn |
| Email, 3. an (kabul edildi) | 133 sn | 15,4 sn |
| Email, 4. an (yanıt geldi) | 136 sn | 9,1 sn |
| SMS, iptal sürerken | 151 sn | 27,5 sn |
| Yarım iş, kayıt da yok | 133 sn | 13,2 sn |
| Kesintide ölen worker (lider de öldü) | 136 sn | 15,6 sn |
| Yarıda kalan iptal | 87 sn | 1,9 sn |
| Her şey kapandı | 139 sn | 6,1 sn |
| Kötü gün | 160 sn | 16,1 sn |
| Sonuçları kaçıran `api` | 303 sn | Hiç durmadı, en uzun ara 2,1 sn |
| Valkey ölümü | 69 sn | Hiç durmadı, en uzun ara 1,9 sn |

Hepsinde bütün sözler ✓. Süreler container'lar geri açıldıktan veya son ölümden sonradır; sınır 150 saniyedir.

- **1. an:** "İş kilitten sonra başlamış olmalı" kuralı yerine doğrudan iz aranır: `runner`'ın kilidini bekleyen bir bağlantı vardır ve kanalda `sending` satırı yoktur. Önceki turun kaydı böylece vurulamaz.
- **İsabet:** Ölümden sonra işin, `worker`'ın ve batch'in değişmediğine yeniden bakılır.
- **`runner`'ın ölümü:** `TestScenario_KilledRunnerKillsOnce`, `runner`'ı öldürme isteğinden önce ve sonra öldürür. İkisinde de servis bir kez ölür.
- **Kaçan an:** `TestScenario_MissedMomentIsUntested`. **Docker yok:** `TestScenario_RefusesDeathsWithoutDocker`.
