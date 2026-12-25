BEGIN;

-- Select AJAX pada form/filter inventaris, pengadaan, dan pengiriman membaca
-- endpoint master (device, outlet, vendor, courier). Berikan izin baca minimum
-- kepada role operasional yang memang sudah memiliki izin modul terkait.
INSERT INTO iam.role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM iam.roles r
CROSS JOIN iam.permissions p
WHERE r.code IN (
    'APOTEKER', 'BRANCH_MGR', 'FINANCE_MGR', 'HO_MANAGER',
    'INVENTORY_MGR', 'PERAWAT', 'PROCUREMENT_MGR'
  )
  AND p.code IN (
    'master:device:read',
    'master:outlet:read',
    'master:vendor:read',
    'master:courier:read'
  )
ON CONFLICT DO NOTHING;

COMMIT;
