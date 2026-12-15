# Fonte — `ambiente`

- **Módulo Go:** `github.com/respublica-br/ambiente`
- **Subpacotes:** `ibama`, `icmbio`, `inpe` (PRODES/DETER), `car-sicar`, `incra-sigef`, `mapbiomas`, `ana`.
- **Armadilhas:** host do INCRA reportado fora do ar em nov/2026; CAR com CAPTCHA e arquivos de vários GB (dado autodeclaratório, sem proprietário público); camada CNARH verificada é de 2022; MapBiomas é CC BY 4.0.

### IBAMA
- CKAN https://dadosabertos.ibama.gov.br/ (aberto na pesquisa): autos de infração, termos de embargo, arrecadação de multas (com dados do autuado e localização), julgamentos, Sinaflor (autorizações florestais), RAPP. CSV/JSON/XML, API CKAN. Licença por conjunto não confirmada.
- Cruzamento: CPF/CNPJ do autuado, número do auto, município/UF, coordenadas/polígono da área embargada. Uma das fontes mais fortes de empresa/pessoa × território × sanção ambiental. Validar mascaramento de CPF campo a campo.

### ICMBio
- Limites de UCs federais (shp), áreas embargadas e autos de infração (xlsx/kml/shp, atualizados em dez/2026 segundo a página), cavernas, RPPNs, espécies ameaçadas. Geoserviços INDE WFS/WMS citados na página oficial. Notícia oficial confirma nome e CPF de infratores publicados. Cruzamento: polígono da UC e do embargo, CPF/CNPJ do autuado, código da UC. Complementar: CNUC/MMA para UCs de todos os entes (https://dados.mma.gov.br/dataset/unidadesdeconservacao, citado, não aberto).

### INCRA — SIGEF/SNCI, assentamentos, quilombos
- Acervo Fundiário: parcelas certificadas SIGEF (pós-2013) e SNCI (anterior) em shapefile por UF, projetos de assentamento, territórios quilombolas. API Sigef-geo só via Conecta.gov.br para órgãos. Cruzamento: geometria da parcela, código da parcela/matrícula, município/UF — não é fonte de proprietário por CPF/CNPJ em massa.
- Risco prático: documentação de terceiros relata que em nov/2026 o host `certificacao.incra.gov.br` não resolvia no DNS. Tratar download direto como instável e prever espelho/cache. SNCR/CCIR: sem base pública em massa confirmada; acesso é o Meu Imóvel Rural com gov.br, só para imóveis do próprio CPF.

### CAR / SICAR
- Nova plataforma de consulta pública em `https://consulta.car.gov.br/` (mapa, demonstrativo, download filtrado até município); downloads estaduais históricos em `https://www.car.gov.br/publico/estados/downloads`. Perímetro do imóvel e camadas declaradas (APP, Reserva Legal, vegetação nativa, área consolidada, hidrografia) em shapefile por UF/camada; download em massa historicamente com CAPTCHA.
- Cruzamento: código CAR (UF + código IBGE de 7 dígitos + hash), `cod_imovel`, polígono. Nome e CPF/CNPJ do proprietário não são exibidos na consulta pública — cruzamento com pessoa/empresa é por sobreposição espacial (SIGEF, embargos, PRODES) ou fonte paga. Dado autodeclaratório: sobreposição é sinal, não prova. Arquivos estaduais de vários GB.

### INPE — PRODES/DETER/queimadas
- TerraBrasilis: PRODES (desmatamento anual desde 1988 na Amazônia Legal, depois outros biomas), DETER (alertas quase diários, polígonos públicos com mínimo de 6,25 ha, Amazônia e Cerrado), focos de calor. Shapefile, CSV, WFS GeoServer (`https://terrabrasilis.dpi.inpe.br/geoserver/deter-amz/ows`, `.../prodes-legal-amz/ows`, citados em fonte verificada). Sem chave. Licença não declarada.
- Cruzamento: geometria + data/ano + classe; sem CPF/CNPJ — espacial contra CAR/SIGEF/embargo. DETER é alerta de fiscalização, não taxa oficial.

### MapBiomas
- Mapas anuais de uso/cobertura desde 1985 (Landsat 30 m), transições, fogo, água, mineração, áreas urbanas; MapBiomas Alerta com alertas validados cruzados com CAR e áreas protegidas (cadastro gratuito segundo guia verificado). Dados CC BY 4.0; toolkit Google Earth Engine (exige conta Google/GEE). Cruzamento: geometria/raster + ano + classe, IBGE nas estatísticas municipais. Para plataforma local, pré-calcular estatísticas por município e por polígono de interesse em vez de servir raster bruto.

### ANA / SNIRH — outorgas (CNARH)
- Serviço ArcGIS REST/OGC FeatureServer de outorgas de uso de água: ato, vigência, finalidade, vazões, corpo hídrico, município/UF, coordenadas. Chaves: número CNARH, coordenadas, ottobacia, número do ato. Nos registros verificados não aparece CPF/CNPJ do outorgado. Camada verificada é versão de 31/08/2022 — validar se há mais nova. Só rios de domínio da União; outorga estadual fica nos órgãos estaduais. HidroWeb não confirmado nesta pesquisa.
