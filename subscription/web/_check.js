
const { createApp, ref, reactive, onMounted, h } = Vue;
const { message, Modal } = antd;

async function api(path, method='GET', body=null){
  const opts={method,headers:{'Authorization':'Bearer '+(localStorage.getItem('sub_admin_token')||'')}};
  if(body){opts.headers['Content-Type']='application/json';opts.body=JSON.stringify(body);}
  const res=await fetch(path,opts);
  const data=await res.json().catch(()=>({}));
  if(res.status===401){localStorage.removeItem('sub_admin_token');location.reload();throw new Error('请先登录');}
  if(!res.ok)throw new Error(data.error||('HTTP '+res.status));
  return data;
}
const fmtTime=t=>t?dayjs(t*1000).format('YYYY-MM-DD HH:mm'):'-';

const StatsPage={
  template:`<div class="page"><a-row :gutter="[16,16]"><a-col :span="8" v-for="s in stats" :key="s.label"><a-card style="text-align:center"><div class="stat-num">{{s.value}}</div><div class="stat-label">{{s.label}}</div></a-card></a-col></a-row></div>`,
  setup(){const stats=ref([]);onMounted(async()=>{try{const d=await api('/admin/stats');stats.value=[{label:'设备总数',value:d.total_devices},{label:'活跃订阅',value:d.active_subscriptions},{label:'7天内到期',value:d.expiring_soon},{label:'未用卡密',value:d.codes_unused},{label:'已用卡密',value:d.codes_used}];}catch(e){message.error(e.message);}});return{stats};}
};

const PlansPage={
  template:`<div class="page">
    <a-card title="新增 / 更新套餐" style="margin-bottom:16px">
      <a-form layout="inline" :model="form">
        <a-form-item label="ID"><a-input v-model:value="form.id" placeholder="vip_month" style="width:140px"/></a-form-item>
        <a-form-item label="名称"><a-input v-model:value="form.name" placeholder="VIP月卡" style="width:140px"/></a-form-item>
        <a-form-item label="价格(分)"><a-input-number v-model:value="form.price_cents"/></a-form-item>
        <a-form-item label="时长(天)"><a-input-number v-model:value="form.duration_days"/></a-form-item>
        <a-form-item label="设备数"><a-input-number v-model:value="form.max_devices"/></a-form-item>
        <a-form-item label="分组"><a-input v-model:value="form.groups" placeholder="basic,premium" style="width:160px"/></a-form-item>
        <a-form-item label="启用"><a-switch v-model:checked="form.enabled"/></a-form-item>
        <a-form-item><a-button type="primary" @click="save">保存</a-button></a-form-item>
      </a-form>
    </a-card>
    <a-card title="套餐列表">
      <a-table :dataSource="plans" :columns="cols" rowKey="id" :pagination="false" size="middle">
        <template #bodyCell="{column,record}">
          <template v-if="column.key==='action'"><a-button type="link" @click="edit(record)">编辑</a-button></template>
          <template v-if="column.dataIndex==='enabled'"><a-tag :color="record.enabled?'green':'default'">{{record.enabled?'启用':'停用'}}</a-tag></template>
        </template>
      </a-table>
    </a-card>
  </div>`,
  setup(){
    const plans=ref([]);
    const form=reactive({id:'',name:'',price_cents:0,duration_days:30,max_devices:1,groups:'',enabled:true});
    const cols=[
      {title:'ID',dataIndex:'id'},{title:'名称',dataIndex:'name'},
      {title:'价格',dataIndex:'price_cents',customRender:({text})=>'¥'+(text/100).toFixed(2)},
      {title:'时长(天)',dataIndex:'duration_days'},
      {title:'设备数',dataIndex:'max_devices'},
      {title:'分组',dataIndex:'site_groups',customRender:({text})=>(text||[]).join(', ')},
      {title:'状态',dataIndex:'enabled',key:'enabled'},
      {title:'操作',key:'action'}
    ];
    async function load(){try{const d=await api('/admin/plans');plans.value=d.plans;}catch(e){message.error(e.message);}}
    async function save(){try{await api('/admin/plans','POST',{id:form.id,name:form.name,price_cents:form.price_cents,duration_days:form.duration_days,max_devices:form.max_devices,site_groups:form.groups.split(',').map(s=>s.trim()).filter(Boolean),enabled:form.enabled});message.success('已保存');load();}catch(e){message.error(e.message);}}
    function edit(p){Object.assign(form,{id:p.id,name:p.name,price_cents:p.price_cents,duration_days:p.duration_days,max_devices:p.max_devices,groups:(p.site_groups||[]).join(','),enabled:p.enabled});}
    onMounted(load);
    return{plans,cols,form,save,edit};
  }
};

const CodesPage={
  template:`<div class="page">
    <a-card title="批量生成卡密" style="margin-bottom:16px">
      <div class="toolbar">
        <a-select v-model:value="form.plan_id" placeholder="选择套餐" style="width:180px"><a-select-option v-for="p in plans" :key="p.id" :value="p.id">{{p.name}}</a-select-option></a-select>
        <a-input-number v-model:value="form.count" :min="1" :max="10000" addon-before="数量"/>
        <a-input v-model:value="form.batch_id" placeholder="批次号" style="width:160px"/>
        <a-input v-model:value="form.prefix" placeholder="前缀" style="width:120px"/>
        <a-button type="primary" @click="gen">生成卡密</a-button>
      </div>
      <div v-if="genResult" class="code-area">{{genResult}}</div>
    </a-card>
    <a-card title="卡密查询">
      <div class="toolbar">
        <a-input v-model:value="batchQuery" placeholder="按批次号查询，留空查最近100条" style="width:300px"/>
        <a-button @click="query">查询</a-button>
      </div>
      <a-table :dataSource="codes" :columns="cols" rowKey="code" size="middle">
        <template #bodyCell="{column,record}">
          <template v-if="column.dataIndex==='status'"><a-tag :color="record.status==='used'?'green':'blue'">{{record.status==='used'?'已用':'未用'}}</a-tag></template>
          <template v-if="column.dataIndex==='activated_at'">{{fmtTime(record.activated_at)}}</template>
        </template>
      </a-table>
    </a-card>
  </div>`,
  setup(){
    const plans=ref([]),codes=ref([]),genResult=ref('');
    const form=reactive({plan_id:'',count:10,batch_id:'',prefix:''});
    const batchQuery=ref('');
    const cols=[
      {title:'卡密',dataIndex:'code',customRender:({text})=>h('code',text)},
      {title:'套餐',dataIndex:'plan_id'},
      {title:'批次',dataIndex:'batch_id'},
      {title:'状态',dataIndex:'status'},
      {title:'设备',dataIndex:'device_id',customRender:({text})=>text||'-'},
      {title:'激活时间',dataIndex:'activated_at'}
    ];
    async function loadPlans(){try{const d=await api('/admin/plans');plans.value=d.plans;if(!form.plan_id&&d.plans.length)form.plan_id=d.plans[0].id;}catch(e){message.error(e.message);}}
    async function gen(){try{const d=await api('/admin/codes','POST',form);genResult.value=d.codes.join('\n');message.success('已生成 '+d.count+' 张');}catch(e){message.error(e.message);}}
    async function query(){try{const q=batchQuery.value?('?batch_id='+encodeURIComponent(batchQuery.value)):'';const d=await api('/admin/codes'+q);codes.value=d.codes;}catch(e){message.error(e.message);}}
    onMounted(loadPlans);
    return{plans,codes,genResult,form,batchQuery,cols,gen,query,fmtTime};
  }
};

const DevicesPage={
  template:`<div class="page">
    <a-card title="设备列表">
      <a-table :dataSource="devices" :columns="cols" rowKey="device_id" size="middle">
        <template #bodyCell="{column,record}">
          <template v-if="column.dataIndex==='last_code'"><code v-if="record.last_code">{{record.last_code}}</code><span v-else>-</span></template>
          <template v-if="column.dataIndex==='expire_at'">{{fmtTime(record.expire_at)}}</template>
          <template v-if="column.dataIndex==='status'"><a-tag :color="record.status==='active'?'green':'red'">{{record.status==='active'?'正常':'封禁'}}</a-tag></template>
          <template v-if="column.dataIndex==='created_at'">{{fmtTime(record.created_at)}}</template>
          <template v-if="column.key==='action'">
            <a-button size="small" type="primary" @click="openExtend(record)">续期</a-button>
            <a-button size="small" :danger="record.status==='active'" @click="toggleBan(record)" style="margin:0 6px">{{record.status==='active'?'封禁':'解封'}}</a-button>
            <a-button size="small" danger @click="openDelete(record)">删除</a-button>
          </template>
        </template>
      </a-table>
    </a-card>
    <a-modal v-model:open="extendVisible" title="续期" @ok="doExtend">
      <p>为设备 <code>{{extendTarget.device_id}}</code> 续期</p>
      <a-input-number v-model:value="extendDays" :min="1" addon-before="天数" style="width:100%"/>
    </a-modal>
    <a-modal v-model:open="deleteVisible" title="删除设备" @ok="doDelete">
      <p>删除设备 <code>{{deleteTarget.device_id}}</code>，此操作不可恢复。</p>
      <a-input-password v-model:value="deletePwd" placeholder="请输入删除密码"/>
    </a-modal>
  </div>`,
  setup(){
    const devices=ref([]);
    const extendVisible=ref(false),deleteVisible=ref(false);
    const extendTarget=reactive({device_id:''}),deleteTarget=reactive({device_id:''});
    const extendDays=ref(30),deletePwd=ref('');
    const cols=[
      {title:'设备ID',dataIndex:'device_id',customRender:({text})=>h('code',text)},
      {title:'卡密',dataIndex:'last_code'},
      {title:'套餐',dataIndex:'plan_name',customRender:({text})=>text||'-'},
      {title:'到期时间',dataIndex:'expire_at'},
      {title:'状态',dataIndex:'status'},
      {title:'注册时间',dataIndex:'created_at'},
      {title:'操作',key:'action'}
    ];
    async function load(){try{const d=await api('/admin/devices');devices.value=d.devices;}catch(e){message.error(e.message);}}
    function openExtend(r){Object.assign(extendTarget,r);extendDays.value=30;extendVisible.value=true;}
    async function doExtend(){try{await api('/admin/devices/'+encodeURIComponent(extendTarget.device_id)+'/extend','POST',{days:extendDays.value});message.success('已续期');extendVisible.value=false;load();}catch(e){message.error(e.message);}}
    async function toggleBan(r){const act=r.status==='active'?'ban':'unban';try{await api('/admin/devices/'+encodeURIComponent(r.device_id)+'/'+act,'POST');message.success('已操作');load();}catch(e){message.error(e.message);}}
    function openDelete(r){Object.assign(deleteTarget,r);deletePwd.value='';deleteVisible.value=true;}
    async function doDelete(){try{await api('/admin/devices/'+encodeURIComponent(deleteTarget.device_id),'DELETE',{delete_password:deletePwd.value});message.success('已删除');deleteVisible.value=false;load();}catch(e){message.error(e.message);}}
    onMounted(load);
    return{devices,cols,extendVisible,deleteVisible,extendTarget,deleteTarget,extendDays,deletePwd,openExtend,doExtend,toggleBan,openDelete,doDelete,fmtTime};
  }
};

const SitesPage={
  template:`<div class="page">
    <a-card title="新增 / 更新站点" style="margin-bottom:16px">
      <a-form layout="inline" :model="form" style="row-gap:12px">
        <a-form-item label="ID"><a-input v-model:value="form.id" placeholder="mysite" style="width:140px"/></a-form-item>
        <a-form-item label="名称"><a-input v-model:value="form.name" placeholder="我的站点" style="width:140px"/></a-form-item>
        <a-form-item label="分组"><a-input v-model:value="form.group" placeholder="basic" style="width:120px"/></a-form-item>
        <a-form-item label="启用"><a-switch v-model:checked="form.enabled"/></a-form-item>
        <a-form-item><a-button type="primary" @click="save">保存</a-button></a-form-item>
      </a-form>
      <a-textarea v-model:value="form.config" :rows="6" placeholder='{"sites":[{"key":"site","name":"站点","type":1,"api":"https://...","searchable":1}]}' style="margin-top:12px"/>
    </a-card>
    <a-card title="站点列表">
      <a-table :dataSource="sites" :columns="cols" rowKey="id" :pagination="false" size="middle">
        <template #bodyCell="{column,record}">
          <template v-if="column.key==='action'"><a-button type="link" @click="edit(record)">编辑</a-button></template>
          <template v-if="column.dataIndex==='enabled'"><a-tag :color="record.enabled?'green':'default'">{{record.enabled?'启用':'停用'}}</a-tag></template>
        </template>
      </a-table>
    </a-card>
  </div>`,
  setup(){
    const sites=ref([]);
    const form=reactive({id:'',name:'',group:'basic',config:'',enabled:true});
    const cols=[{title:'ID',dataIndex:'id'},{title:'名称',dataIndex:'name'},{title:'分组',dataIndex:'group'},{title:'状态',dataIndex:'enabled'},{title:'操作',key:'action'}];
    async function load(){try{const d=await api('/admin/sites');sites.value=d.sites;}catch(e){message.error(e.message);}}
    async function save(){try{await api('/admin/sites','POST',form);message.success('已保存');load();}catch(e){message.error(e.message);}}
    function edit(s){Object.assign(form,{id:s.id,name:s.name,group:s.group,config:s.config,enabled:s.enabled});}
    onMounted(load);
    return{sites,cols,form,save,edit};
  }
};

const VideosPage={
  template:`<div class="page">
    <a-card title="新增 / 更新视频" style="margin-bottom:16px">
      <a-form layout="inline" :model="form" style="row-gap:12px">
        <a-form-item label="ID"><a-input v-model:value="form.id" placeholder="video1" style="width:130px"/></a-form-item>
        <a-form-item label="标题"><a-input v-model:value="form.title" placeholder="视频标题" style="width:160px"/></a-form-item>
        <a-form-item label="分类"><a-select v-model:value="form.category" style="width:140px" placeholder="选择分类"><a-select-option v-for="c in categories" :key="c.name" :value="c.name">{{c.name}}</a-select-option></a-select></a-form-item>
        <a-form-item label="分组"><a-input v-model:value="form.group" style="width:110px"/></a-form-item>
        <a-form-item label="启用"><a-switch v-model:checked="form.enabled"/></a-form-item>
        <a-form-item><a-button type="primary" @click="save">保存</a-button></a-form-item>
      </a-form>
      <a-input v-model:value="form.cover" placeholder="封面 URL" style="margin-top:12px"/>
      <a-textarea v-model:value="form.play_url" :rows="2" placeholder="播放地址：第1集$__HOST__/play/video1.mp4（多集用 # 分隔）" style="margin-top:12px"/>
      <a-input v-model:value="form.file_path" placeholder="文件直链：https://www.meinvzaixian.xyz/d/阿里云/xxx.mp4" style="margin-top:12px"/>
      <a-input v-model:value="form.remark" placeholder="备注（可选）" style="margin-top:12px"/>
    </a-card>
    <a-card title="视频列表">
      <a-table :dataSource="videos" :columns="cols" rowKey="id" size="middle">
        <template #bodyCell="{column,record}">
          <template v-if="column.key==='action'"><a-button type="link" @click="edit(record)">编辑</a-button><a-button type="link" danger @click="del(record)">删除</a-button></template>
          <template v-if="column.dataIndex==='enabled'"><a-tag :color="record.enabled?'green':'default'">{{record.enabled?'启用':'停用'}}</a-tag></template>
        </template>
      </a-table>
    </a-card>
  </div>`,
  setup(){
    const videos=ref([]),categories=ref([]);
    const form=reactive({id:'',title:'',category:'',group:'basic',cover:'',play_url:'',file_path:'',remark:'',enabled:true});
    const cols=[{title:'ID',dataIndex:'id'},{title:'标题',dataIndex:'title'},{title:'分类',dataIndex:'category'},{title:'状态',dataIndex:'enabled'},{title:'操作',key:'action'}];
    async function load(){try{const d=await api('/admin/videos');videos.value=d.videos;}catch(e){message.error(e.message);}}
    async function loadCats(){try{const d=await api('/admin/categories');categories.value=d.categories.filter(c=>c.enabled);}catch(e){}}
    async function save(){try{await api('/admin/videos','POST',form);message.success('已保存');load();}catch(e){message.error(e.message);}}
    function edit(v){Object.assign(form,{id:v.id,title:v.title,category:v.category,group:v.group,cover:v.cover,play_url:v.play_url,file_path:v.file_path,remark:v.remark,enabled:v.enabled});}
    async function del(v){Modal.confirm({title:'确认删除该视频？',onOk:async()=>{try{await api('/admin/videos/'+encodeURIComponent(v.id),'DELETE');message.success('已删除');load();}catch(e){message.error(e.message);}}});}
    onMounted(()=>{load();loadCats();});
    return{videos,categories,cols,form,save,edit,del};
  }
};

const CategoriesPage={
  template:`<div class="page">
    <a-card title="新增 / 更新分类" style="margin-bottom:16px">
      <a-form layout="inline" :model="form">
        <a-form-item label="ID"><a-input v-model:value="form.id" placeholder="jiaocheng" style="width:150px"/></a-form-item>
        <a-form-item label="名称"><a-input v-model:value="form.name" placeholder="教程" style="width:150px"/></a-form-item>
        <a-form-item label="排序"><a-input-number v-model:value="form.sort"/></a-form-item>
        <a-form-item label="启用"><a-switch v-model:checked="form.enabled"/></a-form-item>
        <a-form-item><a-button type="primary" @click="save">保存</a-button></a-form-item>
      </a-form>
    </a-card>
    <a-card title="分类列表">
      <a-table :dataSource="categories" :columns="cols" rowKey="id" :pagination="false" size="middle">
        <template #bodyCell="{column,record}">
          <template v-if="column.key==='action'"><a-button type="link" @click="edit(record)">编辑</a-button><a-button type="link" danger @click="del(record)">删除</a-button></template>
          <template v-if="column.dataIndex==='enabled'"><a-tag :color="record.enabled?'green':'default'">{{record.enabled?'启用':'停用'}}</a-tag></template>
        </template>
      </a-table>
    </a-card>
  </div>`,
  setup(){
    const categories=ref([]);
    const form=reactive({id:'',name:'',sort:0,enabled:true});
    const cols=[{title:'ID',dataIndex:'id'},{title:'名称',dataIndex:'name'},{title:'排序',dataIndex:'sort'},{title:'状态',dataIndex:'enabled'},{title:'操作',key:'action'}];
    async function load(){try{const d=await api('/admin/categories');categories.value=d.categories;}catch(e){message.error(e.message);}}
    async function save(){try{await api('/admin/categories','POST',form);message.success('已保存');load();}catch(e){message.error(e.message);}}
    function edit(c){Object.assign(form,{id:c.id,name:c.name,sort:c.sort,enabled:c.enabled});}
    async function del(c){Modal.confirm({title:'确认删除该分类？',onOk:async()=>{try{await api('/admin/categories/'+encodeURIComponent(c.id),'DELETE');message.success('已删除');load();}catch(e){message.error(e.message);}}});}
    onMounted(load);
    return{categories,cols,form,save,edit,del};
  }
};

const SettingsPage={
  template:`<div class="page">
    <a-card title="删除密码" style="margin-bottom:16px">
      <p style="color:rgba(0,0,0,.55)">删除设备时需要输入这个密码（独立于后台登录密码）</p>
      <div class="toolbar">
        <a-input-password v-model:value="delPwd" placeholder="设置删除密码" style="width:220px"/>
        <a-input-password v-model:value="delPwd2" placeholder="再次输入" style="width:220px"/>
        <a-button type="primary" @click="saveDelPwd">保存删除密码</a-button>
      </div>
      <a-tag :color="delSet?'green':'default'">{{delSet?'已设置':'未设置'}}</a-tag>
    </a-card>
    <a-card title="修改后台密码">
      <div class="toolbar">
        <a-input-password v-model:value="oldPwd" placeholder="旧密码" style="width:220px"/>
        <a-input-password v-model:value="newPwd" placeholder="新密码（至少6位）" style="width:220px"/>
        <a-button type="primary" @click="savePwd">修改密码</a-button>
      </div>
    </a-card>
  </div>`,
  setup(){
    const delPwd=ref(''),delPwd2=ref(''),oldPwd=ref(''),newPwd=ref(''),delSet=ref(false);
    async function load(){try{const d=await api('/admin/settings');delSet.value=d.delete_password_set;}catch(e){message.error(e.message);}}
    async function saveDelPwd(){if(!delPwd.value)return message.error('请输入删除密码');if(delPwd.value!==delPwd2.value)return message.error('两次输入不一致');try{await api('/admin/settings/delete-password','POST',{password:delPwd.value});message.success('已保存');delPwd.value=delPwd2.value='';load();}catch(e){message.error(e.message);}}
    async function savePwd(){if(!oldPwd.value||!newPwd.value)return message.error('请输入旧密码和新密码');try{await api('/admin/settings/admin-password','POST',{old_password:oldPwd.value,new_password:newPwd.value});message.success('密码已修改，请重新登录');setTimeout(()=>{localStorage.removeItem('sub_admin_token');location.reload();},1200);}catch(e){message.error(e.message);}}
    onMounted(load);
    return{delPwd,delPwd2,oldPwd,newPwd,delSet,saveDelPwd,savePwd};
  }
};

const Root={
  setup(){
    const logged=ref(!!localStorage.getItem('sub_admin_token'));
    const collapsed=ref(false);
    const active=ref('stats');
    const loginLoading=ref(false);
    const loginForm=reactive({username:'admin',password:''});
    const pages={stats:StatsPage,plans:PlansPage,codes:CodesPage,devices:DevicesPage,sites:SitesPage,videos:VideosPage,categories:CategoriesPage,settings:SettingsPage};
    const titles={stats:'概览',plans:'套餐',codes:'卡密',devices:'设备',sites:'站点',videos:'视频',categories:'分类',settings:'设置'};
    const currentPage=Vue.computed(()=>pages[active.value]||StatsPage);
    async function doLogin(){
      loginLoading.value=true;
      try{
        const res=await fetch('/api/v1/admin/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:loginForm.username,password:loginForm.password})});
        const data=await res.json().catch(()=>({}));
        if(!res.ok)throw new Error(data.error||'登录失败');
        localStorage.setItem('sub_admin_token',data.token);
        logged.value=true;active.value='stats';message.success('登录成功');
      }catch(e){message.error(e.message);}
      finally{loginLoading.value=false;}
    }
    function logout(){localStorage.removeItem('sub_admin_token');logged.value=false;}
    function onMenu({key}){active.value=key;}
    return{logged,collapsed,active,loginLoading,loginForm,titles,currentPage,doLogin,logout,onMenu};
  },
  template:`<div v-if="!logged" class="login-wrap">
      <a-card class="login-card" title="卡密订阅后台" :bordered="false">
        <a-form :model="loginForm" @finish="doLogin">
          <a-form-item name="username" :rules="[{required:true,message:'请输入账号'}]"><a-input v-model:value="loginForm.username" placeholder="账号" size="large"/></a-form-item>
          <a-form-item name="password" :rules="[{required:true,message:'请输入密码'}]"><a-input-password v-model:value="loginForm.password" placeholder="密码" size="large" @pressEnter="doLogin"/></a-form-item>
          <a-button type="primary" html-type="submit" block size="large" :loading="loginLoading">登录</a-button>
        </a-form>
      </a-card>
    </div>
    <a-layout v-else style="min-height:100vh">
      <a-layout-sider v-model:collapsed="collapsed" :trigger="null" collapsible theme="dark">
        <div class="logo"><div class="logo-dot"></div><span v-if="!collapsed">卡密订阅后台</span></div>
        <a-menu theme="dark" mode="inline" :selectedKeys="[active]" @click="onMenu">
          <a-menu-item key="stats">概览</a-menu-item>
          <a-menu-item key="plans">套餐</a-menu-item>
          <a-menu-item key="codes">卡密</a-menu-item>
          <a-menu-item key="devices">设备</a-menu-item>
          <a-menu-item key="sites">站点</a-menu-item>
          <a-menu-item key="videos">视频</a-menu-item>
          <a-menu-item key="categories">分类</a-menu-item>
          <a-menu-item key="settings">设置</a-menu-item>
        </a-menu>
      </a-layout-sider>
      <a-layout>
        <a-layout-header style="background:#fff;padding:0 20px;display:flex;justify-content:space-between;align-items:center;border-bottom:1px solid #f0f0f0">
          <div style="display:flex;align-items:center;gap:12px">
            <a-button type="text" @click="collapsed=!collapsed" style="font-size:16px">☰</a-button>
            <span style="font-weight:500">{{titles[active]}}</span>
          </div>
          <a-button type="link" danger @click="logout">退出登录</a-button>
        </a-layout-header>
        <a-layout-content><component :is="currentPage"/></a-layout-content>
      </a-layout>
    </a-layout>`
};

const app=createApp(Root);
app.use(antd);
app.mount('#app');
